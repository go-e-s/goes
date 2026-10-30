// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// This is a UDP server and REST client that forwards ciphered packets between
// VPN guests.
package vpn_exchange

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
	vpn_label "github.com/platinasystems/goes/v2/pkg/vpn/vpn-label"
	vpn_msg "github.com/platinasystems/goes/v2/pkg/vpn/vpn-msg"
	vpn_rest_client "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-client"
	vpn_rest_errors "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-errors"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	vpn_sub "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sub"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet"
	"github.com/platinasystems/goes/v2/pkg/xnet/xnetip"
	"github.com/platinasystems/goes/v2/pkg/xsignal"
)

type exchange struct {
	rc     *vpn_rest_client.Client
	start  int64
	stream *vpn_msg.Stream
	sub    vpn_sub.ByIndex
}

func Feature(ctx context.Context, args []string) error {
	var wg sync.WaitGroup
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_msg.Flags)
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "VPN-EXCHANGE"
	err := flagset.Parse(args[1:], `
usage: VPN-EXCHANGE [-flags] <registry-url>
Exchange ciphered packets between guests.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Incomplete("registry-url")
	}

	alarm := make(chan os.Signal, 2)
	signal.Notify(alarm, xsignal.Alarm)
	defer signal.Stop(alarm)

	ctx, cancel := context.WithCancel(ctx)
	defer goes.Trace.Println("stopped")
	defer wg.Wait()

	x := &exchange{
		start: time.Now().UnixMicro(),
		sub:   make(vpn_sub.ByIndex),
	}
	if x.rc, err = vpn_rest_client.New(args[0]); err != nil {
		return err
	}
	defer x.rc.Close()
	if err = x.rc.VcsCheck(ctx); err != nil {
		return err
	}

	port, err := x.rc.CheckinExchange(ctx, uint16(vpn_msg.Flags.Port))
	if err != nil {
		return err
	} else if port == 0 {
		return xerrors.Invalid("port")
	}

	if x.stream, err = vpn_msg.NewStream(); err != nil {
		return err
	}
	defer x.stream.Close()

	wg.Go(func() { x.stream.RxRoutine(ctx) })
	wg.Go(func() { x.stream.TxRoutine(ctx) })
	wg.Go(func() { x.rc.Service(ctx) })

	goes.Trace.Println("start exchange", vpn_id.Me)
	defer cancel()
	defer goes.Trace.Println("stopping exchange", vpn_id.Me, "...")

	tkr := time.NewTicker(30 * time.Second)
	defer tkr.Stop()

selection:
	for err == nil {
		select {
		case <-ctx.Done():
			break selection
		case <-alarm:
			goes.Trace.Disable()
		case <-tkr.C:
			x.rc.QueueVcsCheck(ctx)
		case v, ok := <-x.rc.Response():
			if !ok {
				break selection
			} else if err, ok = v.(error); ok {
				goes.Errata.Print(err)
				if !vpn_rest_errors.NeedsRestart(err) {
					err = nil
				}
			} else if sub, ok := v.(*vpn_sub.Subscriber); !ok {
				goes.Errata.Printf("invalid response: %T", v)
			} else if sub == nil {
				goes.Errata.Println("nil subscriber")
			} else {
				x.sub[sub.Id.Index()] = sub
				goes.Trace.Println("guest", sub)
			}
		case m, ok := <-x.stream.RxC:
			if !ok {
				break selection
			}
			if len(m.Data) < vpn_label.Size {
				vpn_msg.Put(m)
				goes.Errata.Print("underrun")
			} else {
				x.FromVpn(ctx, m)
			}
		}
	}
	return err
}

func (x *exchange) FromVpn(ctx context.Context, m *xnet.Msg) {
	tid, fid := vpn_label.Scan(m.Data)
	ti, fi := tid.Index(), fid.Index()

	if from, fok := x.sub[fi]; !fok ||
		from.Id.Version() != fid.Version() {
		x.rc.QueueWhois(ctx, fi)
		goes.Trace.Println("whois from", fi)
	} else if fid == tid {
		if err := from.HelloCheck(m); err == nil {
			from.AP = xnetip.Unmap4In6(m.AddrPort)
			hello, err := vpn_msg.NewGreeting(x.start, 0)
			if err != nil {
				goes.Errata.Println(err)
			} else {
				goes.Trace.Println("hello reply", from)
				hello.AddrPort = from.AP
				x.stream.Queue(ctx, m)
			}
		} else {
			goes.Errata.Println(err)
		}
	} else if to, tok := x.sub[ti]; !tok ||
		to.Id.Version() != tid.Version() {
		x.rc.QueueWhois(ctx, ti)
		goes.Trace.Println("whois to", ti)
	} else if !to.AP.IsValid() {
		goes.Trace.Println("dropped", from.Name(), "-> unaddressed",
			to.Name())
	} else {
		m.AddrPort = to.AP
		x.stream.Queue(ctx, m)
		goes.Trace.Println("forward", from.Name(), "->", to.Name())
		return
	}
	vpn_msg.Put(m)
}
