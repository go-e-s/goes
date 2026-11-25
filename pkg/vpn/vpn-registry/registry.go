// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// This provides a web server providing a REST interface to persistent
// files and ephemeral tables.  It's also the primary UDP message exchange.
package vpn_registry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/kvc"
	"github.com/platinasystems/goes/v2/pkg/program"
	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
	vpn_label "github.com/platinasystems/goes/v2/pkg/vpn/vpn-label"
	vpn_msg "github.com/platinasystems/goes/v2/pkg/vpn/vpn-msg"
	vpn_rest_errors "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-errors"
	vpn_rest_header "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-header"
	vpn_rest_path "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-path"
	vpn_rest_receipt "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-receipt"
	vpn_rest_rsvp "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-rsvp"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	vpn_sub "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sub"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xmaps"
	"github.com/platinasystems/goes/v2/pkg/xnet"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
	"github.com/platinasystems/goes/v2/pkg/xnet/xnetip"
	"github.com/platinasystems/goes/v2/pkg/xos"
	"github.com/platinasystems/goes/v2/pkg/xpem"
	"github.com/platinasystems/goes/v2/pkg/xsignal"
)

const (
	DefaultAdminsFile    = "vpn_admins.cfg"
	DefaultExchangesFile = "vpn_exchanges.cfg"
	DefaultHostsFile     = "vpn_hosts.cfg"
	DefaultZonesFile     = "vpn_zones.cfg"
)

type invitation struct {
	from, to vpn_id.Id
	text     []byte
}

type registry struct {
	Admins      string       `flag:"admins" usage:"Config file listing subscriber admins. (or $GOES_VPN_ADMINS)"`
	Domain      string       `flag:"domain" usage:"Search domain suffix."`
	Exchanges   string       `flag:"exchanges" usage:"Config file listing guest exhange assignment and exchange port numbers. (or $GOES_VPN_EXCHANGES)"`
	Hosts       string       `flag:"hosts" usage:"Config file listing static address assignments. (or $GOES_VPN_HOSTS)"`
	Port        uint         `flag:"port" usage:"REST listener."`
	Prefix      netip.Prefix `flag:"prefix" usage:"VPN prefix."`
	SSLServerCN string       `flag:"ssl-server-cn" usage:"REST server common name or $SSL_SERVER_CN."`
	Zones       string       `flag:"zones" usage:"Config or state file listing subscriber zone assignments. (or $GOES_VPN_ZONES)"`

	wg sync.WaitGroup

	stream *vpn_msg.Stream

	start struct {
		time      time.Time
		unixmicro int64
		header    string
	}

	vcsrev string

	subs vpn_sub.List

	invitations []*invitation

	subAddressed vpn_sub.ByAddress

	exchangeAssignment map[string][]string

	admin, subNamed vpn_sub.ByName

	pending vpn_sub.List

	rsvpC chan *vpn_rest_rsvp.RSVP

	hosts struct {
		addr map[string]netip.Addr
		name map[netip.Addr]string
	}

	http *http.Server
	url  *url.URL

	topAddr netip.Addr

	zoneBitByName map[string]uint8
}

func newRegistry() (*registry, error) {
	var ok bool
	var err error

	reg := new(registry)

	reg.Admins, ok = os.LookupEnv("GOES_VPN_ADMINS")
	if ok {
		reg.Admins = DefaultAdminsFile
	}

	reg.Domain = ".example.platina.io."

	reg.Exchanges, ok = os.LookupEnv("GOES_VPN_EXCHANGES")
	if !ok {
		reg.Exchanges = DefaultExchangesFile
	}

	reg.Hosts, ok = os.LookupEnv("GOES_VPN_HOSTS")
	if !ok {
		reg.Hosts = DefaultHostsFile
	}

	reg.Port = 8003

	reg.Prefix = netip.MustParsePrefix("fc00:1234::/64")
	if s, err := os.Hostname(); err != nil {
		reg.SSLServerCN = "localhost"
	} else if i := strings.Index(s, "."); i > 0 {
		reg.SSLServerCN = s[:i]
	} else {
		reg.SSLServerCN = s
	}

	reg.Zones, ok = os.LookupEnv("GOES_VPN_ZONES")
	if !ok {
		reg.Zones = DefaultZonesFile
	}

	reg.start.time = time.Now()
	reg.start.unixmicro = reg.start.time.UnixMicro()
	reg.start.header = fmt.Sprint(reg.start.unixmicro)

	reg.vcsrev, err = program.MainVersion()
	if err != nil {
		return reg, err
	}

	reg.subAddressed = make(vpn_sub.ByAddress)
	reg.admin = make(vpn_sub.ByName)
	reg.subNamed = make(vpn_sub.ByName)

	reg.exchangeAssignment = make(map[string][]string)

	reg.rsvpC = make(chan *vpn_rest_rsvp.RSVP, 1)

	reg.hosts.addr = make(map[string]netip.Addr)
	reg.hosts.name = make(map[netip.Addr]string)

	reg.zoneBitByName = make(map[string]uint8)

	return reg, err
}

func Feature(ctx context.Context, args []string) error {
	reg, err := newRegistry()
	if err != nil {
		return err
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(reg)
	flagset.Struct(&vpn_msg.Flags)
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "REGISTRY"
	err = flagset.Parse(args[1:], `
usage: REGISTRY [-flags]
A RESTful WWW server and packet exchange.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if err = vpn_sec.ScanConfigFile(); err != nil {
		return err
	}
	if err = vpn_sec.ScanOptionalStateFile(); err != nil {
		return err
	}
	if err = vpn_sec.Configure(); err != nil {
		return err
	}
	vpn_sec.TLSConfig.ClientAuth = tls.RequestClientCert

	if len(reg.Domain) == 0 {
		return xerrors.Incomplete("domain")
	}
	if !strings.HasSuffix(reg.Domain, ".") {
		reg.Domain = fmt.Sprint(reg.Domain, ".")
	}
	if !strings.HasPrefix(reg.Domain, ".") {
		reg.Domain = fmt.Sprint(".", reg.Domain)
	}

	vpn_id.Me = 0
	vpn_label.Self = vpn_label.Make(vpn_id.Me, vpn_id.Me)

	if err = reg.loadAdmins(); err != nil {
		return err
	}
	if err = reg.loadHosts(); err != nil {
		return err
	}
	if err = reg.loadExchanges(); err != nil {
		return err
	}
	if err = reg.loadZones(); err != nil {
		return err
	}

	reg.http = &http.Server{
		Addr:      fmt.Sprint(":", reg.Port),
		Handler:   reg,
		TLSConfig: &vpn_sec.TLSConfig,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
	}

	alarm := make(chan os.Signal, 2)
	signal.Notify(alarm, xsignal.Alarm)
	defer signal.Stop(alarm)

	defer goes.Trace.Println("stopped main")
	defer reg.wg.Wait()

	ctx, cancel := context.WithCancel(ctx)

	if reg.stream, err = vpn_msg.NewStream(); err != nil {
		return err
	}
	defer reg.stream.Close()

	reg.wg.Go(func() { reg.stream.RxRoutine(ctx) })
	reg.wg.Go(func() { reg.stream.TxRoutine(ctx) })

	reg.wg.Go(func() { reg.shutdown(ctx) })
	reg.wg.Go(reg.restsvc)

	goes.Trace.Println("start main")
	defer cancel()
	defer goes.Trace.Println("stopping main...")

selection:
	for {
		select {
		case <-ctx.Done():
			break selection
		case <-alarm:
			goes.Info.Toggle()
			goes.Trace.Disable()
		case rsvp, ok := <-reg.rsvpC:
			if !ok {
				break selection
			}
			reg.rest(rsvp)
		case m, ok := <-reg.stream.RxC:
			if !ok {
				break selection
			}
			if len(m.Data) < vpn_id.Size {
				goes.Errata.Print("underrun")
				vpn_msg.Put(m)
			} else {
				reg.fromVpn(ctx, m)
			}
		}
	}
	return nil
}

func (reg *registry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()

	if !req.TLS.HandshakeComplete {
		vpn_rest_errors.ReportUnauthorized(w, "incomplete handshake")
		return
	}

	if len(req.URL.Path) == 0 || req.URL.Path == "/" {
		if req.Method != http.MethodGet {
			vpn_rest_errors.ReportNotAllowed(w, req.Method)
		} else {
			reg.dir(w)
		}
		return
	}

	for _, prefix := range vpn_rest_path.Roots {
		if strings.HasPrefix(req.URL.Path, prefix) {
			reg.queueReq(w, req)
			return
		}
	}
	if req.Method == http.MethodGet {
		reg.file(w, strings.TrimPrefix(req.URL.Path, "/"))
	} else {
		vpn_rest_errors.ReportNotAllowed(w, req.Method)
	}
}

func (reg *registry) approve(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatchingAdmin(rsvp)
	if err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.Approve)
	if len(args) == 0 {
		return xerrors.Incomplete("subscriber")
	}
	name := args[0]
	if _, err = os.Stat(goes.Dir.State); err != nil {
		if os.IsNotExist(err) {
			err = os.MkdirAll(goes.Dir.State, 0755)
		}
		if err != nil {
			return err
		}
	}
	i, sub := reg.lookupPending(name)
	if i < 0 || sub == nil {
		return xerrors.NotFound(name)
	}

	if err := reg.rezone(rsvp, sub); err != nil {
		return err
	}

	reg.pending = slices.Delete(reg.pending, i, i+1)
	err = xpem.AppendFile(vpn_sec.StateFile(), &pem.Block{
		Type:  xpem.BlockTypeCertificate,
		Bytes: sub.DER,
	})
	if err != nil {
		return err
	}

	if err := reg.assignAddr(sub); err != nil {
		return err
	}

	reg.subNamed[name] = sub
	sub.Id = vpn_id.Id(len(reg.subs))
	reg.subs = append(reg.subs, sub)

	return nil
}

func (reg *registry) assertAdmin(rsvp *vpn_rest_rsvp.RSVP) error {
	return reg.assertMember(rsvp, reg.admin)
}

func (reg *registry) assertMember(
	rsvp *vpn_rest_rsvp.RSVP, club vpn_sub.ByName,
) error {
	if err := reg.assertPeer0(rsvp); err != nil {
		return err
	}
	cn := rsvp.Req.TLS.PeerCertificates[0].Subject.CommonName
	for i, peer := range rsvp.Req.TLS.PeerCertificates {
		if peer.Subject.CommonName != cn {
			return fmt.Errorf("name[%d](%s) != name[%d](%s)",
				i, peer.Subject.CommonName, 0, cn)
		}
	}
	for _, peer := range rsvp.Req.TLS.PeerCertificates {
		for _, c := range vpn_sec.TLSConfig.Certificates {
			if peer.Equal(c.Leaf) {
				return nil
			}
		}
	}
	if sub, ok := club[cn]; ok {
		for _, peer := range rsvp.Req.TLS.PeerCertificates {
			if peer.Equal(sub.Cert) {
				return nil
			}
		}
	}
	return xerrors.Label(fs.ErrPermission, cn)
}

func (reg *registry) assertPeer0(rsvp *vpn_rest_rsvp.RSVP) (err error) {
	if len(rsvp.Req.TLS.PeerCertificates) == 0 ||
		rsvp.Req.TLS.PeerCertificates[0] == nil {
		err = vpn_rest_errors.Unauthorized("no client certificate")
	}
	return
}

func (reg *registry) assertSubscriber(rsvp *vpn_rest_rsvp.RSVP) error {
	return reg.assertMember(rsvp, reg.subNamed)
}

func (reg *registry) assertVcsMatch(rsvp *vpn_rest_rsvp.RSVP) (err error) {
	sl, ok := rsvp.Req.Header[vpn_rest_header.VcsRevision]
	if !ok || len(sl) == 0 {
		err = xerrors.Label(vpn_rest_errors.ErrVcsMatch, "missing-vcs")
	} else if sl[0] != reg.vcsrev {
		err = xerrors.Label(vpn_rest_errors.ErrVcsMatch, "mismatched-vcs")
	}
	return
}

func (reg *registry) assertVcsMatchingAdmin(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatch(rsvp)
	if err == nil {
		err = reg.assertAdmin(rsvp)
	}
	return err
}

func (reg *registry) assertVcsMatchingPeer0(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatch(rsvp)
	if err == nil {
		err = reg.assertPeer0(rsvp)
	}
	return err
}

func (reg *registry) assertVcsMatchingSubscriber(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatch(rsvp)
	if err == nil {
		err = reg.assertSubscriber(rsvp)
	}
	return err
}

func (reg *registry) assignAddr(sub *vpn_sub.Subscriber) error {
	var found bool
	cn := sub.Cert.Subject.CommonName
	if sub.Addr, found = reg.hosts.addr[cn]; found {
		reg.subAddressed[sub.Addr] = sub
		return nil
	}
	if !reg.topAddr.IsValid() {
		reg.topAddr = reg.Prefix.Masked().Addr()
	}
	reg.topAddr = reg.topAddr.Next()
	for {
		if _, found = reg.hosts.name[reg.topAddr]; !found {
			break
		}
		reg.topAddr = reg.topAddr.Next()
	}
	if !reg.Prefix.Contains(reg.topAddr) {
		return xerrors.Unavailable("address")
	}
	sub.Addr = reg.topAddr
	reg.subAddressed[sub.Addr] = sub
	return nil
}

// single threaded operations
func (reg *registry) queueReq(w http.ResponseWriter, req *http.Request) {
	w.Header().Add(vpn_rest_header.UnixMicroStart, reg.start.header)
	w.Header().Add(vpn_rest_header.VcsRevision, reg.vcsrev)

	rsvp := vpn_rest_rsvp.Get()
	rsvp.ResponseWriter = w
	rsvp.Req = req

	ctx := req.Context()
	select {
	case <-ctx.Done():
		rsvp.Put()
	case reg.rsvpC <- rsvp:
		select {
		case <-ctx.Done():
		case <-rsvp.Done():
			rsvp.Put()
		}
	}
}

func (reg *registry) checkin(rsvp *vpn_rest_rsvp.RSVP) (
	*vpn_sub.Subscriber, error,
) {
	if err := reg.assertVcsMatchingPeer0(rsvp); err != nil {
		return nil, err
	}

	peer0 := rsvp.Req.TLS.PeerCertificates[0]
	cn := peer0.Subject.CommonName

	sub, ok := reg.subNamed[cn]
	if !ok {
		return nil, xerrors.NotFound(cn)
	}
	sub.Id.Revise()

	return sub, nil
}

func (reg *registry) checkinExchange(rsvp *vpn_rest_rsvp.RSVP) error {
	sub, err := reg.checkin(rsvp)
	if sub == nil {
		return err
	}

	sub.Zones = vpn_sub.AllZones
	if sub.Port == 0 {
		qv := rsvp.Req.URL.Query()
		if !qv.Has("port") {
			return xerrors.Broken("unassigned port")
		}
		s := qv.Get("port")
		u, err := strconv.ParseUint(s, 10, 16)
		if err != nil {
			return xerrors.Label(err, "port")
		}
		sub.Port = uint16(u)
	}
	fmt.Fprint(rsvp, uint(sub.Id), " ", sub.Port)
	return err
}

func (reg *registry) checkinGuest(rsvp *vpn_rest_rsvp.RSVP) error {
	sub, err := reg.checkin(rsvp)
	if err != nil {
		return err
	}

	sub.EncapKey, err = io.ReadAll(rsvp.Req.Body)
	if err != nil {
		return err
	}

	if len(sub.ExchangePrecedence) == 0 {
		qv := rsvp.Req.URL.Query()
		if qv.Has("exchanges") {
			s := qv.Get("exchanges")
			if len(s) > 0 {
				sub.ExchangePrecedence = strings.Split(s, ",")
			}
		}
	}
	rsvp.Header().Set("Content-Type", "application/json")
	receipt := vpn_rest_receipt.Guest{
		Id:     sub.Id,
		Prefix: netip.PrefixFrom(sub.Addr, reg.Prefix.Bits()),

		ExchangePrecedence: sub.ExchangePrecedence,
	}
	b, err := json.Marshal(&receipt)
	if err == nil {
		rsvp.Write(b)
	}
	return err
}

func (reg *registry) deny(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingAdmin(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.Deny)
	if len(args) == 0 {
		return xerrors.Incomplete("subscriber")
	}
	name := args[0]
	i, sub := reg.lookupPending(name)
	if i < 0 || sub == nil {
		return xerrors.NotFound(name)
	}
	reg.pending = slices.Delete(reg.pending, i, i+1)
	return nil
}

func (reg *registry) dir(w http.ResponseWriter) {
	w.Header().Add(vpn_rest_header.UnixMicroStart, reg.start.header)
	w.Header().Add(vpn_rest_header.VcsRevision, reg.vcsrev)
	names := []string{vpn_rest_path.MainPlatform()}
	filepath.WalkDir(goes.Dir.Data,
		func(path string, entry fs.DirEntry, err error) error {
			if path == goes.Dir.Data || entry == nil || err != nil {
				return err
			}
			if entry.Type().IsRegular() {
				name := strings.TrimPrefix(path, goes.Dir.Data)
				names = append(names, name)
			}
			return nil
		})
	slices.Sort(names)
	for _, name := range names {
		fmt.Fprintln(w, name)
	}
}

func (reg *registry) dnsAnswer(
	query *xdnsmessage.Message,
) (reply *xdnsmessage.Message) {
	reply = xdnsmessage.NewMessage()
	reply.Addr = query.Addr
	reply.ID = query.ID
	reply.HF = xdnsmessage.HFResponse
	reply.OpCode = query.OpCode
	reply.Questions = query.Questions
	if len(query.Questions) == 0 {
		reply.RCode = xdnsmessage.RCodeFormatError
		return
	}
	if query.OpCode != xdnsmessage.OpCodeQuery {
		reply.RCode = xdnsmessage.RCodeNotImplemented
		return
	}
	reply.RCode = xdnsmessage.RCodeSuccess
	for _, q := range query.Questions {
		switch q.Type {
		case xdnsmessage.TypeA, xdnsmessage.TypeAAAA:
			reg.dnsAnswerAddr(q, reply)
		case xdnsmessage.TypePTR:
			reg.dnsAnswerName(q, reply)
		default:
			goes.Errata.Println("unsupported query:", q.Type)
			reply.RCode = xdnsmessage.RCodeNotImplemented
		}
		if reply.RCode != xdnsmessage.RCodeSuccess {
			break
		}
	}
	return
}

func (reg *registry) dnsAnswerAddr(
	q xdnsmessage.WireQuestion,
	r *xdnsmessage.Message,
) {
	name := q.Name.String()
	if !strings.HasSuffix(name, reg.Domain) {
		goes.Trace.Print("domain(", name, ") !=", reg.Domain)
		return
	}
	name = strings.TrimSuffix(name, reg.Domain)
	sub, ok := reg.subNamed[name]
	if !ok {
		goes.Trace.Println(name, "not found")
		return
	}
	if sub.Addr.Is4() && q.Type != xdnsmessage.TypeA {
		return
	}
	if sub.Addr.Is6() && q.Type != xdnsmessage.TypeAAAA {
		return
	}
	var resource xdnsmessage.TypedResource
	if sub.Addr.Is4() {
		resource = xdnsmessage.TypeAResource{sub.Addr}
	} else if sub.Addr.Is6() {
		resource = xdnsmessage.TypeAAAAResource{sub.Addr}
	}
	if resource != nil {
		goes.Trace.Println(name, sub.Addr)
		r.Answers = append(r.Answers,
			xdnsmessage.WireResource{
				Name:          q.Name,
				Duration:      3600 * time.Second,
				Class:         xdnsmessage.ClassINET,
				TypedResource: resource,
			})
	}
}

func (reg *registry) dnsAnswerName(
	q xdnsmessage.WireQuestion,
	r *xdnsmessage.Message,
) {
	addr := xdnsmessage.ParsePTR(q.Name.String())
	if !addr.IsValid() {
		r.RCode = xdnsmessage.RCodeFormatError
		return
	}
	sub, ok := reg.subAddressed[addr]
	if !ok {
		goes.Trace.Println(addr, "not found")
		return
	}
	name := sub.Name()
	if !strings.HasPrefix(reg.Domain, ".") {
		name += "."
	}
	name += reg.Domain
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	r.Answers = append(r.Answers, xdnsmessage.WireResource{
		Name:     q.Name,
		Duration: 3600 * time.Second,
		Class:    xdnsmessage.ClassINET,
		TypedResource: xdnsmessage.TypeCNAMEResource{
			xdnsmessage.MakeUniqueString(name),
		},
	})
}

func (reg *registry) dnsQuery(rsvp *vpn_rest_rsvp.RSVP) (err error) {
	var b []byte

	if rsvp.Req.Method == http.MethodPost {
		b, err = io.ReadAll(rsvp.Req.Body)
	} else if ev := rsvp.Req.URL.Query().Get("dns"); len(ev) == 0 {
		err = xerrors.Incomplete("dns")
	} else if b, err = base64.StdEncoding.DecodeString(ev); err != nil {
		b, err = base64.URLEncoding.DecodeString(ev)
	}
	if err != nil {
		return
	}

	query := xdnsmessage.NewMessage()
	defer query.Free()

	if err = query.UnmarshalBinary(b); err != nil {
		goes.Errata.Println(err)
		return
	}

	answer := reg.dnsAnswer(query)
	defer answer.Free()

	rsvp.Header().Set("Content-Type", "application/dns-message")
	b, err = answer.AppendTo(make([]byte, 0, 4<<10))
	if err == nil {
		rsvp.Write(b)
	}
	return
}

func (reg *registry) dumpSubscribers(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	blk := pem.Block{
		Type: "CERTIFICATE",
	}
	for _, sub := range reg.subNamed {
		blk.Bytes = sub.DER
		if err := pem.Encode(rsvp, &blk); err != nil {
			fmt.Fprintln(rsvp, err)
			break
		}
	}
	return nil
}

func (reg *registry) fromVpn(ctx context.Context, m *xnet.Msg) {
	tid, fid := vpn_label.Scan(m.Data)

	if fi := fid.Index(); fi >= len(reg.subs) {
		goes.Trace.Println("dropped from unknown", fid)
	} else if from := reg.subs[fi]; from == nil {
		goes.Trace.Println("dropped unregistered from", fi)
	} else if from.Id.Version() != fid.Version() {
		goes.Trace.Print("dropped ", from.Name(),
			", version ", from.Id.Version(), " != ", fid.Version())
	} else if fid == tid {
		if err := from.HelloCheck(m); err == nil {
			from.AP = xnetip.Unmap4In6(m.AddrPort)
			hello, err := vpn_msg.NewGreeting(reg.start.unixmicro, 0)
			if err != nil {
				panic(err)
			}
			if hello != nil {
				goes.Trace.Println("hello reply", from)
				hello.AddrPort = from.AP
				reg.stream.Queue(ctx, hello)
			}
		} else {
			goes.Errata.Println(err)
		}
	} else if ti := tid.Index(); ti >= len(reg.subs) {
		goes.Trace.Println("dropped", from.Name(), "-> unknown")
	} else if to := reg.subs[ti]; to == nil {
		goes.Trace.Println("dropped unregistered to", ti)
	} else if to.Id.Version() != tid.Version() {
		goes.Trace.Print("dropped ", from.Name(), " -> ", to.Name(),
			", version ", to.Id.Version(), " != ", tid.Version())
	} else if !to.AP.IsValid() {
		goes.Trace.Println("dropped", from.Name(), "-> unaddressed",
			to.Name())
	} else {
		m.AddrPort = to.AP
		reg.stream.Queue(ctx, m)
		goes.Trace.Println("forward", from.Name(), "->", to.Name())
		return
	}
	vpn_msg.Put(m)
}

func (reg *registry) file(w http.ResponseWriter, name string) error {
	goes.Trace.Println(http.MethodGet, name)

	w.Header().Add(vpn_rest_header.UnixMicroStart, reg.start.header)
	w.Header().Add(vpn_rest_header.VcsRevision, reg.vcsrev)

	if name == vpn_rest_path.MainPlatform() {
		f, err := os.Open(program.Path())
		if err != nil {
			return err
		}
		io.Copy(w, f)
		f.Close()
		return nil
	}

	name = filepath.Join(goes.Dir.Data, name)
	if fi, err := os.Stat(name); err != nil {
		return err
	} else if !fi.Mode().IsRegular() {
		return xerrors.Label(vpn_rest_errors.ErrUnprocessable,
			"irregular file")
	} else if f, err := os.Open(name); err != nil {
		return err
	} else {
		io.Copy(w, f)
		f.Close()
	}
	return nil
}

func (reg *registry) invite(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	from := reg.subNamed[rsvp.Req.TLS.PeerCertificates[0].Subject.CommonName]
	text, err := io.ReadAll(rsvp.Req.Body)
	if err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.Invite)
	if len(args) == 0 {
		return xerrors.Incomplete("subscriber")
	}
	s := args[0]
	to, ok := reg.subNamed[s]
	if !ok {
		return xerrors.NotFound(s)
	}
	for i, x := range reg.invitations {
		if x.from == to.Id && x.to == from.Id {
			rsvp.Write(x.text)
			reg.invitations = slices.
				Delete(reg.invitations, i, i+1)
			return nil
		}
	}
	reg.invitations = append(reg.invitations, &invitation{
		from: from.Id,
		to:   to.Id,
		text: text,
	})
	return nil
}

func (reg *registry) inZone(
	rsvp *vpn_rest_rsvp.RSVP, sub *vpn_sub.Subscriber,
) bool {
	if err := reg.assertPeer0(rsvp); err != nil {
		return false
	}
	peer0 := rsvp.Req.TLS.PeerCertificates[0]
	if peer0 == nil {
		return false
	}
	peer, ok := reg.subNamed[peer0.Subject.CommonName]
	if !ok || peer == nil || !peer0.Equal(peer.Cert) {
		return false
	}
	bothZones := sub.Zones | peer.Zones
	eitherZones := sub.Zones & peer.Zones
	t := bothZones == 0 || bothZones == vpn_sub.AllZones || eitherZones != 0
	if !t {
		goes.Trace.Printf("%s isn't in %s's zone (%#b, %#b)",
			peer.Name(), sub.Name(), peer.Zones, sub.Zones)
	}
	return t
}

func (reg *registry) marshalSub(
	rsvp *vpn_rest_rsvp.RSVP, sub *vpn_sub.Subscriber,
) error {
	b, err := json.MarshalIndent(sub, "", "  ")
	if err == nil {
		rsvp.Write(b)
	}
	return err
}

func cfgdata(fn string, dirs ...string) ([]byte, error) {
	if filepath.Base(fn) != fn {
		return os.ReadFile(fn)
	}
	for _, dir := range dirs {
		data, err := os.ReadFile(filepath.Join(dir, fn))
		if err == nil || !errors.Is(err, fs.ErrNotExist) {
			return data, err
		}
	}
	return nil, nil
}

func (reg *registry) loadAdmins() error {
	data, err := cfgdata(reg.Admins, goes.Dir.Config)
	if err != nil || len(data) == 0 {
		return err
	}
	err = kvc.RangeText(data, SplitConfLine, reg.loadAdminsKeyValues)
	return xerrors.Label(err, reg.Admins)
}

func (reg *registry) loadAdminsKeyValues(
	lno int, key string, values []string,
) error {
	if sub, ok := reg.subNamed[key]; ok {
		reg.admin[key] = sub
	}
	return nil
}

func (reg *registry) loadExchanges() error {
	data, err := cfgdata(reg.Exchanges, goes.Dir.Config)
	if err != nil || len(data) == 0 {
		return err
	}
	err = kvc.RangeText(data, SplitConfLine, reg.loadExchangesKeyValues)
	return xerrors.Label(err, reg.Exchanges)
}

func (reg *registry) loadExchangesKeyValues(
	lno int, key string, values []string,
) error {
	if len(values) < 0 {
		return xerrors.Incomplete(reg.Exchanges, lno)
	} else if sub, ok := reg.subNamed[key]; !ok {
		return xerrors.NotFound(reg.Exchanges, lno, key)
	} else {
		reg.exchangeAssignment[key] = values
		// if key'd value is an interger, use as exchange port number.
		if len(values) == 1 {
			u, e := strconv.ParseUint(values[0], 0, 16)
			if e == nil {
				sub.Port = uint16(u)
			}
		}
	}
	return nil
}

func (reg *registry) loadHosts() error {
	data, err := cfgdata(reg.Hosts, goes.Dir.Config)
	if err != nil || len(data) == 0 {
		return err
	}
	err = kvc.RangeText(data, SplitConfLine, reg.loadHostsKeyValues)
	if err != nil {
		err = xerrors.Label(err, reg.Hosts)
	}
	return err
}

func (reg *registry) loadHostsKeyValues(
	lno int, key string, values []string,
) error {
	addr, err := netip.ParseAddr(key)
	if err != nil {
		return xerrors.Label(err, lno)
	}
	if !reg.Prefix.Contains(addr) {
		return xerrors.Range(lno, "prefix", reg.Prefix)
	}
	reg.hosts.name[addr] = values[0]
	for _, hn := range values {
		reg.hosts.addr[hn] = addr
	}
	return nil
}

func (reg *registry) loadZones() error {
	data, err := cfgdata(reg.Zones, goes.Dir.Config, goes.Dir.State)
	if err != nil || len(data) == 0 {
		return err
	}
	err = kvc.RangeText(data, SplitConfLine, reg.loadZonesKeyValues)
	if err != nil {
		err = xerrors.Label(err, reg.Zones)
	}
	return err
}

func (reg *registry) loadZonesKeyValues(
	lno int, key string, values []string,
) error {
	sub, ok := reg.subNamed[key]
	if !ok {
		return xerrors.Label(xerrors.NotFound(key), lno)
	}
	if len(values) == 0 {
		return nil
	}
	if values[0] == "*" {
		sub.Zones = vpn_sub.AllZones
		return nil
	}
	for _, name := range values {
		bit, ok := reg.zoneBitByName[name]
		if !ok {
			if n := len(reg.zoneBitByName); n >= 8 {
				err := xerrors.Range(name)
				return xerrors.Label(err, key, lno)
			} else {
				bit = uint8(n)
				reg.zoneBitByName[name] = bit
				goes.Trace.Println("zone", name, "bit", bit)
			}
		}
		sub.Zones |= 1 << bit
	}
	return nil
}

func (reg *registry) lookupPending(name string) (int, *vpn_sub.Subscriber) {
	for i, sub := range reg.pending {
		if name == sub.Name() {
			return i, sub
		}
	}
	return -1, nil
}

func (reg *registry) reload(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatchingAdmin(rsvp)
	if err != nil {
	} else if err = reg.loadAdmins(); err != nil {
	} else if err = reg.loadHosts(); err == nil {
		err = reg.loadExchanges()
	}
	return err
}

func (reg *registry) rest(rsvp *vpn_rest_rsvp.RSVP) {
	defer rsvp.Done()
	goes.Trace.
		Println(rsvp.Req.RemoteAddr, rsvp.Req.Method, rsvp.Req.URL.Path)
	switch rsvp.Req.Method {
	case http.MethodGet:
		switch {
		case rsvp.Req.URL.Path == vpn_rest_path.DnsQuery:
			rsvp.ReportErr(reg.dnsQuery(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.Certify:
			// empty response so that client may retrieve this
			// certificate from TLS negotiation.
			rsvp.ReportErr(reg.assertVcsMatch(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowAddress):
			rsvp.ReportErr(reg.showAddress(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowAdmins):
			rsvp.ReportErr(reg.showAdmins(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.ShowDomain:
			fmt.Fprintln(rsvp, reg.Domain)
		case rsvp.Req.URL.Path == vpn_rest_path.ShowExchanges:
			rsvp.ReportErr(reg.showExchanges(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.ShowPending:
			rsvp.ReportErr(reg.showPending(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.ShowPrefix:
			fmt.Fprintln(rsvp, reg.Prefix)
		case rsvp.Req.URL.Path == vpn_rest_path.ShowStart:
			fmt.Fprintln(rsvp, reg.start.time)
		case rsvp.Req.URL.Path == vpn_rest_path.ShowStatus:
			fmt.Fprintln(rsvp, "OK")
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscriberAddressed):
			rsvp.ReportErr(reg.showSubscriberAddressed(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscriberId):
			rsvp.ReportErr(reg.showSubscriberId(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscriberNamed):
			rsvp.ReportErr(reg.showSubscriberNamed(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscribersAll):
			rsvp.ReportErr(reg.showSubscribersAll(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscribersIn):
			rsvp.ReportErr(reg.showSubscribersIn(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscribersMatching):
			rsvp.ReportErr(reg.showSubscribersMatching(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.ShowSubscribersOn):
			rsvp.ReportErr(reg.showSubscribersOn(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.ShowRegistryVersion:
			fmt.Fprintln(rsvp, reg.vcsrev)
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.WhoisAddressed):
			rsvp.ReportErr(reg.whoisAddressed(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.WhoisId):
			rsvp.ReportErr(reg.whoisId(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.WhoisNamed):
			rsvp.ReportErr(reg.whoisNamed(rsvp))
		default:
			rsvp.ReportErr(xerrors.NotFound(rsvp.Req.URL.Path))
		}
	case http.MethodPost:
		switch {
		case rsvp.Req.URL.Path == vpn_rest_path.DnsQuery:
			rsvp.ReportErr(reg.dnsQuery(rsvp))
		default:
			rsvp.ReportErr(xerrors.NotFound(rsvp.Req.URL.Path))
		}
	case http.MethodPut:
		switch {
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.Approve):
			rsvp.ReportOk(reg.approve(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.CheckinExchange):
			rsvp.ReportErr(reg.checkinExchange(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.CheckinGuest:
			rsvp.ReportErr(reg.checkinGuest(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.Deny):
			rsvp.ReportOk(reg.deny(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.DumpSubscribers:
			rsvp.ReportErr(reg.dumpSubscribers(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.Invite):
			rsvp.ReportErr(reg.invite(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.Reload:
			rsvp.ReportOk(reg.reload(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.ReviseIds:
			rsvp.ReportErr(reg.reviseIds(rsvp))
		case rsvp.Req.URL.Path == vpn_rest_path.Subscribe:
			rsvp.ReportErr(reg.subscribe(rsvp))
		case strings.HasPrefix(rsvp.Req.URL.Path,
			vpn_rest_path.Unsubscribe):
			rsvp.ReportOk(reg.unsubscribe(rsvp))
		default:
			rsvp.ReportErr(xerrors.NotFound(rsvp.Req.URL.Path))
		}
	default:
		rsvp.ReportErr(xerrors.Label(vpn_rest_errors.ErrNotAllowed,
			rsvp.Req.Method))
	}
}

func (reg *registry) restsvc() {
	goes.Trace.Println("start rest", reg.http.Addr)
	err := xerrors.Suppress(reg.http.ListenAndServeTLS("", ""),
		http.ErrServerClosed)
	if err == nil {
		goes.Trace.Println("stopped rest", reg.http.Addr)
	} else {
		goes.Errata.Println("quit rest", reg.http.Addr, err)
	}
}

func (reg *registry) reviseIds(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	data, err := io.ReadAll(rsvp.Req.Body)
	if err != nil {
		return err
	}
	for i, n := 0, 0; i < len(data); i += n {
		var id vpn_id.Id
		n, err = xnet.ByteOrderDecode(data[i:], &id)
		if err != nil {
			return err
		}
		idi := id.Index()
		if idi >= len(reg.subs) {
			return xerrors.NotFound(id.String())
		}
		sub := reg.subs[idi]
		if sub == nil {
			return xerrors.Unavailable("subscriber", idi)
		}
		n, err = xnet.ByteOrderEncode(data[i:], sub.Id)
		if err != nil {
			return err
		}
	}
	rsvp.Write(data)
	return nil
}

func (reg *registry) rezone(
	rsvp *vpn_rest_rsvp.RSVP, sub *vpn_sub.Subscriber,
) error {
	s := rsvp.Req.URL.Query().Get("zones")
	if len(s) == 0 {
		return nil
	}
	zones := strings.Split(s, ",")
	if len(zones) == 0 {
		return nil
	}
	for _, s := range zones {
		if s == "*" {
			sub.Zones = vpn_sub.AllZones
			break
		} else if bit, ok := reg.zoneBitByName[s]; ok {
			sub.Zones |= 1 << bit
		} else if n := len(reg.zoneBitByName); n < 8 {
			sub.Zones |= 1 << n
			reg.zoneBitByName[s] = uint8(n)
		} else {
			return xerrors.Range(s)
		}
	}
	path := filepath.Join(goes.Dir.State, reg.Zones)
	perm := fs.FileMode(0644)
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode()
	}
	f, err := xos.AppendFile(path, perm)
	if err == nil {
		defer f.Close()
		fmt.Fprintln(f, sub.Name(), strings.Join(zones, " "))
	}
	return err
}

func (reg *registry) showAddress(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowAddress)
	if len(args) > 0 {
		if sub, ok := reg.subNamed[args[0]]; !ok {
			return xerrors.NotFound(args[0])
		} else {
			fmt.Fprintln(rsvp, sub.Addr)
		}
	} else {
		for _, sub := range reg.subs {
			if sub != nil && sub.Addr.IsValid() {
				fmt.Fprintln(rsvp, sub.Addr, sub.Name())
			}
		}
	}
	return nil
}

func (reg *registry) showAdmins(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	keys := xmaps.Keys(reg.admin)
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintln(rsvp, "-", k)
	}
	return nil
}

func (reg *registry) showExchanges(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	for _, sub := range reg.subs {
		if sub != nil && sub.Port != 0 {
			fmt.Fprintln(rsvp, sub)
		}
	}
	return nil
}

func (reg *registry) showPending(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatchingSubscriber(rsvp)
	if err != nil {
	} else if len(reg.pending) == 0 {
		err = xerrors.Label(vpn_rest_errors.ErrNone, "pending")
	} else {
		for _, sub := range reg.pending {
			err = xpem.ExecuteTemplate(rsvp, "cert", sub)
			if err != nil {
				break
			}
		}
	}
	return err
}

func (reg *registry) showSubscriberAddressed(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowSubscriberAddressed)
	if len(args) == 0 {
		return xerrors.Incomplete("address")
	}
	s := args[0]
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return err
	}
	sub, ok := reg.subAddressed[addr]
	if ok {
		fmt.Fprintln(rsvp, sub)
		return nil
	}
	for _, sub := range reg.subs {
		if sub != nil && sub.AP.IsValid() &&
			sub.AP.Addr().Compare(addr) == 0 {
			fmt.Fprintln(rsvp, sub)
			return nil
		}
	}
	return xerrors.NotFound(s)
}

func (reg *registry) showSubscriberId(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowSubscriberId)
	if len(args) == 0 {
		return xerrors.Incomplete("id")
	}
	i, err := strconv.ParseInt(args[0], 10, 32)
	if err != nil {
		return err
	}
	if i < 0 || int(i) >= len(reg.subs) {
		return xerrors.Range("id")
	}
	sub := reg.subs[i]
	if sub == nil {
		return fmt.Errorf("%d: unsubscribed", i)
	}
	fmt.Fprintln(rsvp, sub)
	return nil
}

func (reg *registry) showSubscriberNamed(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowSubscriberNamed)
	if len(args) == 0 {
		return xerrors.Incomplete("name")
	}
	name := args[0]
	if name == "self" {
		name = rsvp.Req.TLS.PeerCertificates[0].Subject.CommonName
	}
	sub, ok := reg.subNamed[name]
	if !ok {
		return xerrors.NotFound(name)
	}
	fmt.Fprintln(rsvp, sub)
	return nil
}

func (reg *registry) showSubscribersAll(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	clone := make([]*vpn_sub.Subscriber, len(reg.subs))
	copy(clone, reg.subs)
	slices.SortFunc(clone, func(subi, subj *vpn_sub.Subscriber) int {
		return subi.Cmp(subj)
	})
	for _, sub := range clone {
		if sub != nil {
			fmt.Fprintln(rsvp, sub)
		}
	}
	return nil
}

func (reg *registry) showSubscribersIn(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowSubscribersIn)
	if len(args) == 0 {
		return xerrors.Incomplete("zone")
	}
	zb, ok := reg.zoneBitByName[args[0]]
	if !ok {
		return xerrors.Invalid(args[0])
	}
	zone := uint8(1 << zb)
	if zone == 0 {
		return xerrors.Range(args[0])
	}
	for _, sub := range reg.subs {
		if sub == nil {
			continue
		}
		if sub.Zones&zone == zone {
			fmt.Fprintln(rsvp, sub)
		}
	}
	return nil
}

func (reg *registry) showSubscribersMatching(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatchingSubscriber(rsvp)
	if err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowSubscribersMatching)
	if len(args) == 0 {
		return xerrors.Incomplete("glob")
	}
	for _, sub := range reg.subs {
		var ok bool
		if sub == nil {
			continue
		}
		if ok, err = filepath.Match(args[0], sub.Name()); err != nil {
			break
		} else if ok {
			fmt.Fprintln(rsvp, sub)
		}
	}
	return err
}

func (reg *registry) showSubscribersOn(rsvp *vpn_rest_rsvp.RSVP) error {
	if err := reg.assertVcsMatchingSubscriber(rsvp); err != nil {
		return err
	}
	args := rsvp.ReqArgs(vpn_rest_path.ShowSubscribersOn)
	if len(args) == 0 {
		return xerrors.Incomplete("exchange")
	}
	for _, sub := range reg.subs {
		if sub == nil {
			continue
		}
		for _, ex := range sub.ExchangePrecedence {
			if ex == args[0] {
				fmt.Fprintln(rsvp, sub)
				break
			}
		}
	}
	return nil
}

func (reg *registry) shutdown(ctx context.Context) {
	<-ctx.Done()
	ctx, cancel := context.
		WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	goes.Trace.Print("shutdown ", reg.http.Addr, "...")
	reg.http.Shutdown(ctx)
}

// This has an empty response.  The client will retrieve the server cert
// through its TLS negotiation; then prompt the user to use as root certificate
// authority.
func (reg *registry) subscribe(rsvp *vpn_rest_rsvp.RSVP) error {
	var latest *x509.Certificate
	var matchedsub bool
	err := reg.assertVcsMatch(rsvp)
	if err != nil {
		return err
	}
	if err = reg.assertPeer0(rsvp); err != nil {
		return err
	}
	now := time.Now()
	cn := rsvp.Req.TLS.PeerCertificates[0].Subject.CommonName
	sub, subscribed := reg.subNamed[cn]
	for i, c := range rsvp.Req.TLS.PeerCertificates {
		if c.NotBefore.Compare(now) > 0 {
			continue
		}
		if c.Subject.CommonName != cn {
			return fmt.Errorf("name[%d](%s) != name[%d](%s)",
				i, c.Subject.CommonName, 0, cn)
		}
		if c.NotAfter.Compare(now) > 0 {
			latest = c
		}
		if subscribed && c.Equal(sub.Cert) {
			matchedsub = true
		}
	}
	if subscribed {
		if !matchedsub {
			err = vpn_rest_errors.NameInUse(cn)
		} else if sub.Cert.Equal(latest) {
			err = vpn_rest_errors.AlreadySubscribed(cn)
		} else if sub.Cert.NotAfter.Compare(latest.NotAfter) < 0 {
			err = xpem.AppendFile(vpn_sec.StateFile(), &pem.Block{
				Type:  xpem.BlockTypeCertificate,
				Bytes: latest.Raw,
			})
			if err == nil {
				sub.Cert = latest
				fmt.Fprintln(rsvp, "updated certificate")
			}
		}
	} else if i, _ := reg.lookupPending(cn); i >= 0 {
		err = vpn_rest_errors.AlreadyPendingApproval(cn)
	} else {
		reg.pending = append(reg.pending, vpn_sub.New(latest))
		fmt.Fprintln(rsvp, "pending approval")
	}
	return err
}

func (reg *registry) unsubscribe(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatchingSubscriber(rsvp)
	if err != nil {
		return err
	}
	peer0 := rsvp.Req.TLS.PeerCertificates[0]
	args := rsvp.ReqArgs(vpn_rest_path.Unsubscribe)
	var name string
	if len(args) == 0 {
		name = peer0.Subject.CommonName
	} else {
		name = args[0]
	}
	if sub, found := reg.subNamed[name]; !found {
		err = xerrors.NotFound(name)
	} else if !peer0.Equal(sub.Cert) && reg.assertAdmin(rsvp) != nil {
		err = xerrors.Label(fs.ErrPermission, peer0.Subject.CommonName)
	} else {
		delete(reg.subAddressed, sub.Addr)
		delete(reg.admin, name)
		delete(reg.subNamed, name)
		if i := sub.Id.Index(); i < len(reg.subs) {
			reg.subs[i] = nil
		}
		err = xpem.FilterFile(vpn_sec.StateFile(),
			func(blk *pem.Block) error {
				if blk.Type != xpem.BlockTypeCertificate {
					return nil
				}
				c, err := x509.ParseCertificate(blk.Bytes)
				if err != nil {
					return err
				}
				if c.Subject.CommonName == peer0.
					Subject.CommonName {
					return xpem.ErrMatch
				}
				return nil
			})
	}
	return err
}

func (reg *registry) whoisAddressed(rsvp *vpn_rest_rsvp.RSVP) error {
	var addr netip.Addr
	err := reg.assertVcsMatchingSubscriber(rsvp)
	if err != nil {
	} else if args := rsvp.ReqArgs(vpn_rest_path.WhoisAddressed); len(args) == 0 {
		err = xerrors.Incomplete("address")
	} else if addr, err = netip.ParseAddr(args[0]); err != nil {
	} else if sub, ok := reg.subAddressed[addr]; !ok || sub == nil ||
		!reg.inZone(rsvp, sub) {
		err = xerrors.NotFound(args[0])
	} else {
		err = reg.marshalSub(rsvp, sub)
	}
	return err
}

func (reg *registry) whoisId(rsvp *vpn_rest_rsvp.RSVP) error {
	var id vpn_id.Id
	err := reg.assertVcsMatchingSubscriber(rsvp)
	if err != nil {
	} else if args := rsvp.ReqArgs(vpn_rest_path.WhoisId); len(args) == 0 {
		err = xerrors.Incomplete("id")
	} else if id, err = vpn_id.Parse(args[0]); err != nil {
	} else if i := id.Index(); i >= len(reg.subs) ||
		!reg.inZone(rsvp, reg.subs[i]) {
		err = xerrors.NotFound(args[0])
	} else {
		err = reg.marshalSub(rsvp, reg.subs[i])
	}
	return err
}

func (reg *registry) whoisNamed(rsvp *vpn_rest_rsvp.RSVP) error {
	err := reg.assertVcsMatchingSubscriber(rsvp)
	if err != nil {
	} else if args := rsvp.ReqArgs(vpn_rest_path.WhoisNamed); len(args) == 0 {
		err = xerrors.Incomplete("name")
	} else if sub, ok := reg.subNamed[args[0]]; !ok || sub == nil ||
		!reg.inZone(rsvp, sub) {
		err = xerrors.NotFound(args[0])
	} else {
		err = reg.marshalSub(rsvp, sub)
	}
	return err
}

func SplitConfLine(s string) []string {
	s = strings.TrimSpace(s)
	if len(s) == 0 || []rune(s)[0] == '#' {
		return nil
	}
	args := strings.Fields(s)
	for i, arg := range args {
		if len(arg) == 0 || []rune(arg)[0] == '#' {
			args = args[:i]
			break
		}
	}
	return args
}
