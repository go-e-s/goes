// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package nslookup

import (
	"context"
	"fmt"
	"net"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "NSLOOKUP"
	err := flagset.Parse(args[1:], `
usage: NSLOOKUP [-|<name>|<address> [<server>]]
Query internet name server.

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
`, flagset)
	if err != nil {
		return err
	}

	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Unsupported("interactive-mode")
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

	d := xdns.NewDialer(nss...)

	var sep string
	if net.ParseIP(args[0]) == nil {
		for _, fqdn := range rc.FQDN(args[0]) {
			var ips []net.IP
			ips, err = d.Resolver.LookupIP(ctx, "ip", fqdn)
			if err != nil {
				if len(sep) > 0 {
					fmt.Println()
				}
				break
			}
			for _, ip := range ips {
				fmt.Print(sep, ip)
				sep = ", "
			}
			fmt.Println()
		}
	} else {
		var names []string
		names, err = d.Resolver.LookupAddr(ctx, args[0])
		if err == nil {
			for _, name := range names {
				fmt.Print(sep, name)
				sep = ", "
			}
			fmt.Println()
		}
	}
	return err
}
