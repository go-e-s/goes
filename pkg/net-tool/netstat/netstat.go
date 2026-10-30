// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package netstat

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/netif"
	"github.com/platinasystems/goes/v2/pkg/netrt"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet"
)

type netstat struct {
	FibNumber              int    `flag:"F" usage:"FIB number, -1 for current."`
	InterfaceName          string `flag:"I" usage:"Interface name."`
	AddressFamily          string `flag:"f" usage:"Address Family: inet, inet6, link."`
	ShowInterfaceInfo      bool   `flag:"i" usage:"Show interface info."`
	InetFilter             bool   `flag:"inet" usage:"Address filter."`
	Inet6Filter            bool   `flag:"inet6" usage:"Address filter."`
	ShowMemStats           bool   `flag:"m" usage:"Show memory stats."`
	ShowMoreMemStats       bool   `flag:"mm" usage:"Show detailed memory stats."`
	ShowNumeric            bool   `flag:"n" usage:"Show numeric address instead of lookup."`
	ProtNumber             int    `flag:"p" usage:"Protocol number."`
	ShowRouteTable         bool   `flag:"r" usage:"Show routing table."`
	ShowPerProtStats       bool   `flag:"s" usage:"Show per-protocol stats."`
	ShowPerProtNoZeroStats bool   `flag:"ss" usage:"Show per-protocol, non-zero stats."`
	WaitInterval           int    `flag:"w" usage:"Wait interval (seconds)."`
}

func Feature(ctx context.Context, args []string) error {
	var ns netstat
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&ns)
	flagset.Label = "NETSTAT"
	err := flagset.Parse(args[1:], `
usage: NETSTAT [flags]
Prints network status.

  NETSTAT [-AaLlnW] [-f <family> | -p <protocol>]
  NETSTAT [-gilns] [-v] [-f <family>] [-I <interface>]
  NETSTAT -i | -I <interface> [-w <period>] [-c <queue>] [-abdgqRtS]
  NETSTAT -s [-s] [-f <family> | -p <protocol>] [-w <period>]
  NETSTAT -i | -I <interface> -s [-f <family> | -p <protocol>]
  NETSTAT -m [-m]
  NETSTAT -r [-Aaln] [-4|-6]
  NETSTAT -rs [-s]
  NETSTAT -B [-I interface]

Flags:

`, flagset)
	if err != nil {
		return err
	}

	args = flag.Args()

	switch {
	case ns.ShowInterfaceInfo:
		err = ns.showInterfaceInfo(ctx, args)
	case ns.ShowRouteTable:
		err = ns.showRouteTable(ctx, args)
	default:
		err = xerrors.FIXME("show active sockets")
	}
	return err
}

func (ns *netstat) showInterfaceInfo(ctx context.Context, args []string) error {
	fmt.Printf("%-15s", "Name")
	fmt.Printf(" %5s", "MTU")
	fmt.Printf(" %11s", "Ipkts")
	fmt.Printf(" %11s", "Ibytes")
	fmt.Printf(" %11s", "Idrops")
	fmt.Printf(" %11s", "Ierrs")
	fmt.Printf(" %11s", "Opkts")
	fmt.Printf(" %11s", "Obytes")
	fmt.Printf(" %11s", "Odrops")
	fmt.Printf(" %11s", "Oerrs")
	fmt.Printf(" %11s", "Coll")
	fmt.Println()
	show := func(nif *netif.NetIf) {
		fmt.Printf("%-15s", nif.Name)
		fmt.Printf(" %5d", nif.MTU)
		fmt.Printf(" %11d", nif.Rx.Packets)
		fmt.Printf(" %11d", nif.Rx.Bytes)
		fmt.Printf(" %11d", nif.Rx.Drops)
		fmt.Printf(" %11d", nif.Rx.Errors)
		fmt.Printf(" %11d", nif.Tx.Packets)
		fmt.Printf(" %11d", nif.Tx.Bytes)
		fmt.Printf(" %11d", nif.Tx.Drops)
		fmt.Printf(" %11d", nif.Tx.Errors)
		fmt.Printf(" %11d", nif.Collisions)
		fmt.Println()
	}
	if s := ns.InterfaceName; len(s) > 0 {
		nif, err := netif.Named(ctx, s)
		if err != nil {
			return err
		} else {
			show(nif)
		}
	} else if nifs, err := netif.List(ctx); err != nil {
		return err
	} else {
		for _, nif := range nifs {
			select {
			case <-ctx.Done():
				return nil
			default:
				show(nif)
			}
		}
	}
	return nil
}

func (ns *netstat) showRouteTable(ctx context.Context, args []string) error {
	family := xnet.AF_UNSPEC
	if ns.InetFilter {
		family = xnet.AF_INET
	} else if ns.Inet6Filter {
		family = xnet.AF_INET6
	}
	rter, err := netrt.Routes(ctx, family)
	if err != nil {
		return err
	}
	defer rter.Close()
	dstbuf := new(strings.Builder)
	gwbuf := new(strings.Builder)
	flagbuf := new(strings.Builder)
	var dsts, gws, flags, ifnames []string
	for {
		nrt, err := rter.NextRt(ctx)
		if err != nil {
			return err
		} else if nrt == nil {
			break
		}
		dstip := nrt.Dst()
		gwip := nrt.GW()
		line := nrt.Line()
		if !dstip.IsValid() {
			continue
		}
		dstbuf.Reset()
		gwbuf.Reset()
		flagbuf.Reset()
		if dstip.IsUnspecified() {
			fmt.Fprint(dstbuf, "default")
		} else {
			fmt.Fprint(dstbuf, dstip)
		}
		if dstip.Is6() && !gwip.IsValid() {
			if line > 0 {
				nif, err := netif.Indexed(ctx, line)
				if err == nil {
					fmt.Fprint(dstbuf, "%", nif.Name)
				} else {
					fmt.Fprint(dstbuf, "%line#", line)
				}
			}
		}
		if n := nrt.Bits(); n > 0 {
			fmt.Fprint(dstbuf, "/", n)
		}
		if gwip.IsValid() {
			fmt.Fprint(gwbuf, gwip)
		} else if ha := nrt.HA(); len(ha) > 0 {
			s := ha.String()
			gwbuf.WriteString(strings.Replace(s, ":", ".", -1))
		} else if nif, err := netif.Indexed(ctx, line); err == nil {
			gwbuf.WriteString(nif.Name)
		} else {
			fmt.Fprint(gwbuf, "line#", line)
		}
		rtf := nrt.Flags()
		for i, c := range rtfmark {
			if (rtf & (1 << i)) != 0 {
				flagbuf.WriteRune(c)
			}
		}
		dsts = append(dsts, dstbuf.String())
		gws = append(gws, gwbuf.String())
		flags = append(flags, flagbuf.String())
		i := nrt.Index()
		if nif, err := netif.Indexed(ctx, i); err == nil {
			ifnames = append(ifnames, nif.Name)
		} else {
			ifnames = append(ifnames, fmt.Sprint(i))
		}
	}
	wdst := 16
	for _, s := range dsts {
		if n := len(s); n > wdst {
			wdst = n
		}
	}
	wgw := 16
	for _, s := range gws {
		if n := len(s); n > wgw {
			wgw = n
		}
	}
	wflags := 4
	for _, s := range flags {
		if n := len(s); n > wflags {
			wflags = n
		}
	}
	for i := range dsts {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			fmt.Printf("%-*s %-*s %-*s %s\n",
				wdst, dsts[i],
				wgw, gws[i],
				wflags, flags[i],
				ifnames[i])
		}
	}
	return nil
}
