// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2024-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package host

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
)

var explanations = map[xdnsmessage.Type]string{
	xdnsmessage.TypeA:     "has address",
	xdnsmessage.TypeNS:    "name server",
	xdnsmessage.TypeCNAME: "is an alias for",
	xdnsmessage.TypeWKS:   "has well known services",
	xdnsmessage.TypePTR:   "domain name pointer",
	xdnsmessage.TypeHINFO: "host information",
	xdnsmessage.TypeMX:    "mail is handled by",
	xdnsmessage.TypeTXT:   "descriptive text",
	xdnsmessage.TypeX25:   "x25 address",
	xdnsmessage.TypeISDN:  "ISDN address",
	xdnsmessage.TypeSIG:   "has signature",
	xdnsmessage.TypeKEY:   "has key",
	xdnsmessage.TypeAAAA:  "has IPv6 address",
	xdnsmessage.TypeLOC:   "location",
}

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		AlmostAny    bool              `flag:"A" usage:"Like -a but omits RRSIG, NSEC, NSEC3."`
		CmpSOA       bool              `flag:"C" usage:"Compare SOA of authoritative servers."`
		Ndots        uint              `flag:"N: usage:"Number of dots before root lookup is done."`
		Retries      uint              `flag:"R" usage:"UDP retries."`
		TCP          bool              `flag:"T" usage:"TCP mode."`
		UDP          bool              `flag:"U" usage:"UDP mode."`
		Version      bool              `flag:"V" usage:"Print version number and exit."`
		Limit        time.Duration     `flag:"W" usage:"Reply wait limit."`
		Any          bool              `flag:"a" usage:"Equivalent to -v -t ANY"`
		Class        xdnsmessage.Class `flags:"c" usage:"Query class."`
		ListAllHosts bool              `flag:"l" usage:"Using AXFR, list all hosts."`
		Debug        bool              `flag:"m" usage:"Memory debugging."`
		Port         uint              `flag:"p" usage:"Server port."`
		NoRecurse    bool              `flag:"r" usage:"Disable recursive processing."`
		StopOnFail   bool              `flag:"s" usage:"Stop query on SERVFAIL response."`
		Type         xdnsmessage.Type  `flags:t" usage:"Query type."`
		WaitForever  bool              `flag:"w" usage:"Wait forever for a reply."`
	}{
		Limit: 30 * time.Second,

		Class: xdnsmessage.ClassINET,
		Port:  53,
		Type:  xdnsmessage.TypeA,
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "HOST"
	err := flagset.Parse(args[1:], `
usage: HOST [-flags] {name|addess} [server]
Mimic BIND9's DNS lookup utility.

The default server(s) are values associated with "nameserver" keyword(s)
w/in /etc/resolv.conf or the file specified by $RESOLV_WRAPPER_CONF
This dials each server sequentially until successful connection.

These servers may be defined as,
  - http[s]://name[:port]
  - tls://name[:port]
  - name[:port]
  - address[:port]

Having these default ports,
  http    80
  https  443
  tls    853
  tcp/udp 53

FLAGS`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if flags.Version {
		if s, err := program.MainVersion(); err != nil {
			return err
		} else {
			fmt.Println(s)
			return nil
		}
	}

	types := []xdnsmessage.Type{flags.Type}
	if flags.Any || flags.AlmostAny {
		types[0] = xdnsmessage.TypeANY
	} else if flags.Type == xdnsmessage.TypeA {
		types = append(types,
			xdnsmessage.TypeAAAA,
			xdnsmessage.TypeMX)
	}

	rc, err := resolv_conf.New()
	if err != nil {
		return err
	}

	xdns.TLSConfig.InsecureSkipVerify = rc.Options.Bool["skip"]

	var nss []string

	if len(args) > 1 {
		nss = args[1:2]
	} else {
		nss = rc.Nameservers
	}
	if len(nss) == 0 {
		return xerrors.Incomplete("nameservers")
	}

	c, err := xdns.NewResolverDial(nss...)(ctx, "tcp", "")
	if err != nil {
		return err
	}
	defer c.Close()

	b := xdnsmessage.MakeBuffer()
	defer xdnsmessage.FreeBuffer(b)

	var uss []xdnsmessage.UniqueString
	if ip, err := netip.ParseAddr(args[0]); err == nil {
		us := xdnsmessage.MakeUniqueString(xdnsmessage.Reverse(ip))
		uss = append(uss, us)
		flags.Class = xdnsmessage.ClassINET
		types = append(types[:0], xdnsmessage.TypePTR)
	} else {
		fqdns := rc.FQDN(args[0])
		uss = make([]xdnsmessage.UniqueString, len(fqdns))
		for i, fqdn := range fqdns {
			uss[i] = xdnsmessage.MakeUniqueString(fqdn)
		}
	}

outerLoop:
	for _, us := range uss {
		for _, t := range types {
			q := xdnsmessage.NewQuery(!flags.NoRecurse,
				us, flags.Class, t)
			b, err = q.AppendTo(b[:0])
			if err != nil {
				err = xerrors.Label(err, us)
				break outerLoop
			}
			dl := time.Now().Add(flags.Limit)
			dlctx, cancel := context.WithDeadline(ctx, dl)
			b, err = xdns.Ask(dlctx, c, b)
			cancel()
			if err != nil {
				if errors.Is(err, context.Canceled) {
					continue
				}
				err = xerrors.Label(err, us)
				break outerLoop
			}
			var rsp xdnsmessage.Message
			if err = rsp.UnmarshalBinary(b); err != nil {
				break outerLoop
			}
			if rsp.ID != q.ID {
				err = fmt.Errorf("id %d != %d", rsp.ID, q.ID)
				break outerLoop
			}
			for _, a := range rsp.Answers {
				fmt.Print(us, " ")
				s, ok := explanations[a.Type()]
				if ok {
					fmt.Print(s, " ")
				}
				fmt.Println(a)
			}
			break
		}
	}
	return err
}
