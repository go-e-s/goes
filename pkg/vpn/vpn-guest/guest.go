// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// This is a UDP server that, after registry,
// forwards ciphered packets between the VPN exchange
// and a network tunnel interface.
package vpn_guest

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/mlkem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/netif"
	"github.com/platinasystems/goes/v2/pkg/nettun"
	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
	vpn_label "github.com/platinasystems/goes/v2/pkg/vpn/vpn-label"
	vpn_msg "github.com/platinasystems/goes/v2/pkg/vpn/vpn-msg"
	vpn_rest_client "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-client"
	vpn_rest_errors "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-errors"
	vpn_rest_receipt "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-receipt"
	vpn_route "github.com/platinasystems/goes/v2/pkg/vpn/vpn-route"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	vpn_sub "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sub"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet"
	"github.com/platinasystems/goes/v2/pkg/xnet/netpdu"
	"github.com/platinasystems/goes/v2/pkg/xnet/netph"
	"github.com/platinasystems/goes/v2/pkg/xnet/xnetip"
	"github.com/platinasystems/goes/v2/pkg/xpiv"
	"github.com/platinasystems/goes/v2/pkg/xsignal"
)

const (
	FromTunCap = xnet.BatchCap
	ToTunCap   = xnet.BatchCap + 4
)

const (
	IsTap = false

	TunOwner = -1
	TunGroup = -1

	TunPersist = false

	noReplyLimit = 3

	minWhoisRetryTicks = 6
)

var (
	ErrEOC = errors.New("end of channel")
)

type guest struct {
	TunnelUnit int `flag:"t" usage:"Tunnel unit number or $VPN_TUNNEL_UNIT.  Auto selected if negative."`

	PreferredExchanges string `flag:"x", usage:"Comma separated list of preferred exchanges or $VPN_EXCHANGES."`

	wg sync.WaitGroup

	start int64

	rc     *vpn_rest_client.Client
	stream *vpn_msg.Stream

	addressed vpn_sub.ByAddress
	indexed   vpn_sub.ByIndex
	exchanges vpn_sub.List

	prefix netip.Prefix

	//xnet.ByteOrder
	revbuf []byte

	tick uint64

	llu6 netip.Addr

	// msg pending whois response
	pending struct{ rx, tx *xnet.Msg }

	decapKey *mlkem.DecapsulationKey768
	encapKey *mlkem.EncapsulationKey768
	receipt  *vpn_rest_receipt.Guest

	tun   *os.File
	tunpi []byte

	newPeerC chan *vpn_sub.Subscriber

	fromTunC chan *xnet.Msg
	toTunC   chan *xnet.Msg

	fromVpnC <-chan *xnet.Msg
}

func newGuest() (*guest, error) {
	k, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, err
	}
	t := -1
	if s, ok := os.LookupEnv("VPN_TUNNEL_UNIT"); ok {
		if i, err := strconv.ParseInt(s, 10, 32); err != nil {
			return nil, xerrors.Label(err, "$VPN_TUNNEL_UNIT")
		} else {
			t = int(i)
		}
	}
	var x string
	if s, ok := os.LookupEnv("VPN_GUEST_EXCHANGES"); ok {
		x = s
	}
	return &guest{
		TunnelUnit:         t,
		PreferredExchanges: x,
		start:              time.Now().UnixMicro(),
		addressed:          make(vpn_sub.ByAddress),
		indexed:            make(vpn_sub.ByIndex),
		decapKey:           k,
		encapKey:           k.EncapsulationKey(),
	}, nil
}

func Feature(ctx context.Context, args []string) error {
	g, err := newGuest()
	if err != nil {
		return err
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(g)
	flagset.Struct(&vpn_msg.Flags)
	flagset.Struct(&vpn_sec.Flags)
	flagset.Struct(&xpiv.Flags)
	flagset.Label = "VPN-GUEST"
	err = flagset.Parse(args[1:], `
usage: VPN-GUEST [-flags] <registry-url>
Register with VPN then forward ciphered packets between exchange
and tunnel interface.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Incomplete("registry-url")
	}

	goes.Trace.Println("start")
	defer goes.Trace.Println("stopped")

	defer g.wg.Wait()

	if xpiv.Flags.IsEnabled {
		card, err := xpiv.OpenCardNumbered(xpiv.Flags.SN)
		if err != nil {
			return err
		}
		defer card.Close()
		cert, signer, err := card.Signature()
		if err != nil {
			return err
		}
		vpn_sec.HSMCert = cert
		vpn_sec.Signers = []crypto.Signer{signer}
	}

	ctx, cancel := context.WithCancel(ctx)

	if g.rc, err = vpn_rest_client.New(args[0]); err != nil {
		return err
	}
	defer g.rc.Close()
	if err = g.rc.VcsCheck(ctx); err != nil {
		return err
	}

	g.receipt, err = g.rc.CheckinGuest(ctx, g.encapKey.Bytes(),
		g.PreferredExchanges)
	if err != nil {
		return err
	}

	goes.Trace.Printf("receipt.ExchangePrecedence: %q",
		g.receipt.ExchangePrecedence)

	// the registry is always the exchange of last resort
	xcap := 1 + len(g.receipt.ExchangePrecedence)
	g.exchanges = make(vpn_sub.List, 0, xcap)
	regname := g.rc.Reg.Hostname()
	sub, err := g.rc.Whois(ctx, regname)
	if err != nil {
		return fmt.Errorf("%s: %w", regname, err)
	}
	// derrive registry's exchange service AddrPort
	regaddr, _ := netip.AddrFromSlice(g.rc.IPs[0])
	if regaddr.Is4In6() {
		regaddr = regaddr.Unmap()
	}
	if sub.Port == 0 {
		sub.Port = uint16(vpn_msg.Port)
	}
	sub.AP = netip.AddrPortFrom(regaddr, sub.Port)
	g.exchanges.Append(sub)
	g.addressed[sub.Addr] = sub
	g.indexed[sub.Id.Index()] = sub

	for _, name := range g.receipt.ExchangePrecedence {
		if len(name) == 0 {
			goes.Errata.Println("skip missing exchange name")
			continue
		}
		sub, err = g.rc.Whois(ctx, name)
		if err != nil {
			g.exchanges.Append(nil)
			goes.Errata.Printf("%s: %w", name, err)
		} else {
			g.exchanges.Append(sub)
			g.addressed[sub.Addr] = sub
			g.indexed[sub.Id.Index()] = sub
			if sub.Resolve(ctx); !sub.AP.IsValid() {
				goes.Errata.Println("unresolved", sub)
			}
		}
	}

	g.prefix = g.receipt.Prefix.Masked()

	ha := netif.NewHardwareAddr()
	if err = ha.Rand(); err != nil {
		return err
	}

	if g.stream, err = vpn_msg.NewStream(); err != nil {
		return err
	}
	defer g.stream.Close()

	g.wg.Go(func() { g.stream.RxRoutine(ctx) })
	g.wg.Go(func() { g.stream.TxRoutine(ctx) })

	g.HelloToAllExchanges(ctx, 0)

	g.tun, err = nettun.New(g.TunnelUnit, IsTap, TunPersist, TunOwner,
		TunGroup, ha)
	if err != nil {
		return err
	}
	defer g.tun.Close()

	nif, err := netif.Named(ctx, g.tun.Name())
	if err != nil {
		return err
	}
	if nif == nil {
		return xerrors.NotFound(g.tun.Name())
	}

	err = nif.Config(ctx, "up", "mtu", fmt.Sprint(vpn_msg.TunMTU))
	if err != nil {
		return err
	}
	goes.Trace.Println(nif.Name, "up", "mtu", vpn_msg.TunMTU)

	addr := g.receipt.Prefix.Addr()
	if addr.Is6() {
		addr = addr.WithZone(nif.Name)
	}
	bits := 32
	if addr.Is6() {
		bits = 128
	}

	// FIXME may need dst w/ ipv4 VPN
	if err = nif.Add(ctx, addr, netip.Addr{}, bits); err != nil {
		return err
	}
	goes.Trace.Println(nif.Name, addr)

	if err = vpn_route.Add(ctx, g.prefix, nif); err != nil {
		return err
	}
	goes.Trace.Println(nif.Name, g.prefix)
	defer vpn_route.Delete(ctx, g.prefix, nif)

	addrs, err := nif.Addrs()
	if err != nil {
		return err
	} else if len(addrs) > 0 {
		goes.Trace.Println(nif.Name, "addrs", addrs)
	} else if itf, err := net.InterfaceByName(nif.Name); err != nil {
		return err
	} else if addrs, err = itf.Addrs(); err != nil {
		return err
	}
	for _, addr := range addrs {
		p, err := netip.ParsePrefix(addr.String())
		if err == nil {
			pa := p.Addr()
			if pa.IsLinkLocalUnicast() {
				g.llu6 = pa
				break
			}
		}
	}

	tkr := time.NewTicker(10 * time.Second)
	defer tkr.Stop()

	alarm := make(chan os.Signal, 2)
	signal.Notify(alarm, xsignal.Alarm)
	defer signal.Stop(alarm)

	g.wg.Go(func() { g.rc.Service(ctx) })

	g.StartTunneling(ctx)
	defer close(g.toTunC)

	goes.Trace.Println("start guest", vpn_id.Me)
	defer cancel()
	defer goes.Trace.Println("stopping guest", vpn_id.Me, "...")

selection:
	for err == nil {
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-alarm:
			goes.Trace.Toggle()
			goes.Trace.Disable()
		case t := <-tkr.C:
			g.tick += 1
			if (g.tick & 1) == 1 {
				g.HelloToAllExchanges(ctx, t.UnixMicro())
			}
			switch g.tick & 7 {
			case 4:
				g.rc.QueueVcsCheck(ctx)
			case 6:
				g.ReqIdRev(ctx)
			}
		case v, ok := <-g.rc.Response():
			if !ok {
				break selection
			} else if err, ok = v.(error); ok {
				goes.Errata.Print(err)
				if !vpn_rest_errors.NeedsRestart(err) {
					err = nil
				}
			} else if b, ok := v.([]byte); ok {
				g.RevIds(b)
			} else if sub, ok := v.(*vpn_sub.Subscriber); ok {
				g.Found(ctx, sub)
			} else {
				goes.Errata.Printf("invalid response: %T", v)
			}
		case m, ok := <-g.fromTunC:
			if !ok {
				break selection
			}
			g.FromTun(ctx, m)
		case m, ok := <-g.stream.RxC:
			if !ok {
				break selection
			}
			g.FromVpn(ctx, m)
		case sub, ok := <-g.newPeerC:
			if !ok {
				break selection
			}
			goes.Trace.Println("peered w/", sub)
			if m := g.pending.tx; m != nil {
				da, err := netpdu.TunPI(m.Data).ToWhom()
				if err == nil && da.Compare(sub.Addr) == 0 {
					g.pending.tx = nil
					g.FromTun(ctx, m)
				}
			}
			if m := g.pending.rx; m != nil {
				_, from := vpn_label.Scan(m.Data)
				if sub.Id.Index() == from.Index() {
					g.pending.rx = nil
					g.FromVpn(ctx, m)
				}
			}
		}
	}
	return xerrors.Suppress(err, context.Canceled, ErrEOC)
}

func (g *guest) DiscardPending(sub *vpn_sub.Subscriber) {
	if m := g.pending.rx; m != nil {
		_, from := vpn_label.Scan(m.Data)
		if sub.Id.Index() == from.Index() {
			g.pending.rx = nil
			vpn_msg.Put(m)
		}
	}
	if m := g.pending.tx; m != nil {
		da, err := netpdu.TunPI(m.Data).ToWhom()
		if err == nil && da.Compare(sub.Addr) == 0 {
			g.pending.tx = nil
			vpn_msg.Put(m)
		}
	}
}

func (g *guest) NewPendingTx(m *xnet.Msg) {
	if x := g.pending.tx; x != nil {
		vpn_msg.Put(x)
	}
	g.pending.tx = m
}

// returns non-zero indexed exchange or the registry if the indexed exchange
// hasn't replied w/in the noReplyLimit
func (g *guest) Exchange(i int) *vpn_sub.Subscriber {
	if i > 0 && i < len(g.exchanges) {
		if x := g.exchanges[i]; x != nil {
			if x.Ticks(g.tick) < noReplyLimit {
				return x
			}
		}
	}
	return g.exchanges[0]
}

// use first matching exchange or, in last resort, the registry.
func (g *guest) ExchangeMatch(sub *vpn_sub.Subscriber) {
	sub.GXI = 0
	for _, name := range sub.ExchangePrecedence {
		for i, x := range g.exchanges {
			if x != nil && x.Name() == name {
				sub.GXI = i
				return
			}
		}
	}
}

func (g *guest) ExchangeWith(ctx context.Context, x *vpn_sub.Subscriber) {
	name := x.Name()
	if name == g.rc.Reg.Hostname() {
		g.exchanges[0] = x
	} else {
		for i, xname := range g.receipt.ExchangePrecedence {
			if name == xname {
				g.exchanges[1+i] = x
				break
			}
		}
	}
	g.addressed[x.Addr] = x
	g.indexed[x.Id.Index()] = x
	if x.Resolve(ctx); !x.AP.IsValid() {
		goes.Errata.Println(name, "unresolved")
		return
	}
	if hello, err := vpn_msg.NewGreeting(g.start, 0); err != nil {
		goes.Errata.Println(err)
	} else {
		goes.Trace.Println("hello", x)
		hello.AddrPort = x.AP
		g.stream.Queue(ctx, hello)
	}
}

func (g *guest) Found(ctx context.Context, sub *vpn_sub.Subscriber) {
	var cipherText []byte

	if sub == nil {
		goes.Errata.Print("nil subscriber")
		return
	}

	name := sub.Name()

	if name == g.rc.Reg.Hostname() {
		g.ExchangeWith(ctx, sub)
		return
	}
	for _, xname := range g.receipt.ExchangePrecedence {
		if name == xname {
			g.ExchangeWith(ctx, sub)
			return
		}
	}

	g.ExchangeMatch(sub)

	sub.FromMeLabel = vpn_label.Make(vpn_id.Me, sub.Id)
	sub.ToMeLabel = vpn_label.Make(sub.Id, vpn_id.Me)
	g.indexed[sub.Id.Index()] = sub
	g.addressed[sub.Addr] = sub

	goes.Trace.Println(name, "via", g.exchanges[sub.GXI])

	if len(sub.EncapKey) == 0 {
		goes.Errata.Println(name, "unregistered")
		sub.LastTick = g.tick
		g.DiscardPending(sub)
		return
	}
	encap, err := mlkem.NewEncapsulationKey768(sub.EncapKey)
	if err != nil {
		goes.Errata.Println(name, "bad encap key:", err)
		g.DiscardPending(sub)
		return
	}
	sub.SharedKey, cipherText = encap.Encapsulate()

	g.wg.Go(func() {
		invite, err := g.rc.Invite(ctx, name, cipherText)
		if err != nil {
			goes.Errata.Println(name, "invite:", err)
			g.DiscardPending(sub)
			return
		}
		if len(invite) > 0 {
			sub.SharedKey, err = g.decapKey.Decapsulate(invite)
			if err != nil {
				goes.Errata.Println(name, "decap:", err)
				g.DiscardPending(sub)
				return
			}
		}
		if sub.CB, err = aes.NewCipher(sub.SharedKey); err != nil {
			goes.Errata.Println(name, "shared cipher:", err)
			g.DiscardPending(sub)
			return
		}
		sub.GCM, err = cipher.NewGCMWithRandomNonce(sub.CB)
		if err != nil {
			goes.Errata.Println(name, "gcm:", err)
			g.DiscardPending(sub)
			return
		}
		g.newPeerC <- sub
	})
}

func (g *guest) FromTun(ctx context.Context, m *xnet.Msg) {
	if len(g.tunpi) == 0 {
		g.tunpi = make([]byte, netph.TunPISize)
		copy(g.tunpi, m.Data)
		goes.Trace.Printf("tunpi: %x", g.tunpi)
	}
	pdu := netpdu.TunPI(m.Data)
	da, err := pdu.ToWhom()
	if err != nil {
		goes.Errata.Println("dropped:", err)
		vpn_msg.Put(m)
	} else if !da.IsValid() {
		goes.Trace.Println("dropped", pdu)
		vpn_msg.Put(m)
	} else if m.AddrPort = netip.AddrPortFrom(da, 0); da.IsMulticast() {
		goes.Trace.Println("dropped", pdu)
		vpn_msg.Put(m)
	} else if da.Compare(g.receipt.Prefix.Addr()) == 0 {
		goes.Trace.Println("loopback", pdu)
		g.stream.Queue(ctx, m)
	} else if g.llu6.IsValid() && da.Compare(g.llu6) == 0 {
		goes.Trace.Println("loopback", pdu)
		g.stream.Queue(ctx, m)
	} else if !g.prefix.Contains(da) {
		goes.Trace.Println("dropped", pdu)
		vpn_msg.Put(m)
	} else if to, ok := g.addressed[da]; !ok {
		g.NewPendingTx(m)
		g.rc.QueueWhois(ctx, da)
	} else if len(to.EncapKey) == 0 {
		if to.LastTick == 0 || to.Ticks(g.tick) > minWhoisRetryTicks {
			to.LastTick = g.tick
			g.NewPendingTx(m)
			g.rc.QueueWhois(ctx, da)
		} else {
			vpn_msg.Put(m)
		}
	} else if to.GCM == nil {
		goes.Trace.Println("pending invite", da)
		g.NewPendingTx(m)
	} else {
		m.AddrPort = g.Exchange(to.GXI).AP
		goes.Trace.Print("tx ", to.Name(), " via ", m.AddrPort,
			netpdu.Mark, pdu)
		m.Data = to.GCM.Seal(m.Data[:0], nil, m.Data, to.FromMeLabel)
		to.CB.Encrypt(m.Data[:aes.BlockSize], m.Data[:aes.BlockSize])
		m.Data = append(m.Data, to.FromMeLabel...)
		g.stream.Queue(ctx, m)
	}
}

func (g *guest) FromVpn(ctx context.Context, m *xnet.Msg) {
	tid, fid := vpn_label.Scan(m.Data)
	fi := fid.Index()
	from, ok := g.indexed[fi]
	if !ok || from.Id.Version() != fid.Version() {
		if cur := g.pending.rx; cur != nil {
			vpn_msg.Put(cur)
		}
		g.pending.rx = m
		goes.Trace.Println("queue whois", fid)
		g.rc.QueueWhois(ctx, fid)
	} else if tid == fid {
		if err := from.HelloCheck(m); err == nil {
			goes.Trace.Println("hello from", from)
			from.LastTick = g.tick
			from.AP = xnetip.Unmap4In6(m.AddrPort)
			if from.AP.Port() == 0 {
				from.AP = netip.
					AddrPortFrom(from.AP.Addr(), vpn_msg.Port)
			}
		} else {
			goes.Errata.Println(err)
		}
		vpn_msg.Put(m)
	} else if tid != vpn_id.Me {
		goes.Trace.Println("dropped from", from.Name(), "to", tid)
		vpn_msg.Put(m)
	} else {
		g.Rx(ctx, from, m)
	}
}

func (g *guest) HelloToAllExchanges(ctx context.Context, now int64) {
	if now == 0 {
		now = time.Now().UnixMicro()
	}
	for i, x := range g.exchanges {
		if x == nil {
			var name string
			names := g.receipt.ExchangePrecedence
			if i == 0 {
				name = g.rc.Reg.Hostname()
			} else if i > len(names) {
				goes.Errata.Println("index", i, "exceeds",
					names)
				continue
			} else {
				name = g.receipt.ExchangePrecedence[i-1]
				if len(name) == 0 {
					goes.Errata.Println("no name at", i,
						"of", names)
					continue
				}
			}
			goes.Trace.Println("queue whois", name)
			g.rc.QueueWhois(ctx, name)
			continue
		}
		if !x.AP.IsValid() {
			if x.Resolve(ctx); !x.AP.IsValid() {
				goes.Errata.Println("unresolved", x)
				continue
			}
		}
		if x.AP.Port() == 0 {
			x.AP = netip.AddrPortFrom(x.AP.Addr(), vpn_msg.Port)
		}
		hello, err := vpn_msg.NewGreeting(g.start, now)
		if err != nil {
			goes.Errata.Println(err)
		} else {
			goes.Trace.Println("hello to", x)
			hello.AddrPort = x.AP
			if !g.stream.Queue(ctx, hello) {
				break
			}
		}
	}
}

func (g *guest) ReqIdRev(ctx context.Context) {
	var err error
	n := len(g.indexed)
	if n == 0 {
		return
	}
	if len(g.revbuf) == 0 {
		g.revbuf = make([]byte, 0, n*vpn_id.Size)
	} else {
		g.revbuf = g.revbuf[:0]
	}
	for _, sub := range g.indexed {
		g.revbuf, err = xnet.ByteOrderAppend(g.revbuf, sub.Id)
		if err != nil {
			goes.Errata.Print(err)
		}
	}
	goes.Trace.Println("req revision of", n, "peer(s)")
	g.rc.QueueReviseIds(ctx, g.revbuf)
}

func (g *guest) RevIds(b []byte) {
	n := len(b) / vpn_id.Size
	if n == 0 {
		goes.Trace.Print("no revised peers")
		return
	}
	for len(b) >= vpn_id.Size {
		var peerid vpn_id.Id
		var err error
		b, err = xnet.ByteOrderRemove(b, &peerid)
		if err != nil {
			goes.Errata.Print(err)
			break
		}
		if sub, ok := g.indexed[peerid.Index()]; !ok {
			goes.Errata.Println(peerid, xerrors.ErrNotFound)
		} else if sub.Id.Version() != peerid.Version() {
			goes.Trace.Println("must update", sub.Name())
			sub.EncapKey = sub.EncapKey[:0]
			sub.SharedKey = sub.SharedKey[:0]
			sub.CB = nil
			sub.GCM = nil
			sub.LastTick = g.tick
		}
	}
	goes.Trace.Println("revised", n, "peer(s)")
}

func (g *guest) Rx(
	ctx context.Context, from *vpn_sub.Subscriber, m *xnet.Msg,
) {
	var err error
	defer vpn_msg.Put(m)

	name := from.Name()
	if from.CB == nil || from.GCM == nil {
		goes.Trace.Println("dropped ", name, "w/o handshake")
		return
	}
	from.CB.Decrypt(m.Data[:aes.BlockSize], m.Data[:aes.BlockSize])
	i := len(m.Data) - vpn_label.Size
	m.Data, err = from.GCM.Open(m.Data[:0], nil, m.Data[:i], m.Data[i:])
	if err != nil {
		goes.Trace.Print("rx ", name, netpdu.Mark, err)
		return
	}
	if len(g.tunpi) > 0 {
		copy(m.Data, g.tunpi)
	}
	ap := xnetip.Unmap4In6(m.AddrPort)
	pdu := netpdu.TunPI(m.Data)
	if _, err = g.tun.Write(m.Data); err != nil {
		goes.Errata.Print("rx ", name, " via ", ap, netpdu.Mark, err)
	} else {
		goes.Trace.Print("rx ", name, " via ", ap, netpdu.Mark, pdu)
	}
}

func (g *guest) StartTunneling(ctx context.Context) {
	g.newPeerC = make(chan *vpn_sub.Subscriber, 1)
	g.fromTunC = make(chan *xnet.Msg, FromTunCap)
	g.toTunC = make(chan *xnet.Msg, ToTunCap)
	name := g.tun.Name() + " read service"
	g.wg.Go(func() {
		const kind = "read service"
		goes.Trace.Println("start", name, kind)
		err := vpn_msg.ReadService(g.fromTunC, g.tun)
		if err != nil {
			goes.Errata.Println("quit", name, kind, err)
		} else {
			goes.Trace.Println("stopped", name, kind)
		}
	})
	g.wg.Go(func() {
		const kind = "write service"
		goes.Trace.Println("start", name, kind)
		err := vpn_msg.WriteService(g.tun, g.toTunC)
		if err != nil {
			goes.Errata.Println("quit", name, kind, err)
		} else {
			goes.Trace.Println("stopped", name, kind)
		}
	})
}
