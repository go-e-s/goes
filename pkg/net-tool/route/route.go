// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package route

import (
	"context"
	"fmt"
	"net"
	"strings"
	"unicode"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/netif"
	"github.com/platinasystems/goes/v2/pkg/netrt"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xexec"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

type route struct {
	mode struct {
		Debug   bool `flag:"d" usage:"Debug mode."`
		Numeric bool `flag:"n" usage:"Numeric address mode."`
		Test    bool `flag:"t" usage:"Test mode."`
	}
	cmd   string
	flags struct {
		HostDest  bool   `flag:"host" usage:"Host <destination>."`
		Inet4     bool   `flag:"inet" usage:"Address hint or filter."`
		AkaInet4  func() `flag:"4" usage:"aka -inet"`
		Inet6     bool   `flag:"inet6" usage:"Address hint or filter."`
		AkaInet6  func() `flag:"6" usage:"aka -inet6"`
		Iface     bool   `flag:"iface" usage:"Gateway is a point-to-point interface name."`
		AkaIface  func() `flag:"interface" usage:"aka -iface"`
		NetDest   bool   `flag:"net" usage:"Network <destination>."`
		PrefixLen int    `flag:"prefixlen" usage:"If >= 0, use instead of 1st arg/<suffix> or 3rd arg."`
		fib       string
		jail      string
		gw        gatewayFlags
	}
	fibs []int
	rc   *resolv_conf.ResolvConf
	r    *net.Resolver
}

func Feature(ctx context.Context, args []string) error {
	var rt route
	rt.flags.PrefixLen = -1
	rt.flags.AkaInet4 = func() { rt.flags.Inet4 = true }
	rt.flags.AkaInet6 = func() { rt.flags.Inet6 = true }
	rt.flags.AkaIface = func() { rt.flags.Iface = true }
	rt.fibs = []int{-1}
	rt.flags.gw.init()
	modeset := goes.NewFlagSet(args[0])
	modeset.Struct(&rt.mode)
	modeset.CompleteParm = func(a []string) (c []string) {
		var s string
		switch len(a) {
		case 0:
		case 1:
			s = args[0]
		default:
			return nil
		}
		for _, cmd := range Commands {
			if len(s) == 0 || strings.HasPrefix(cmd, s) {
				c = append(c, cmd)
			}
		}
		return
	}
	modeset.Label = "ROUTE"
	err := modeset.Parse(args[1:], `
usage: ROUTE [-mode] <command> \
	[[-flags] <destination> [[options] <gateway> [mask]]]
Manage network route table(s).`, "\n\n", modeset)
	if err != nil {
		return err
	}
	args = modeset.Args()
	if len(args) == 0 {
		return xerrors.Incomplete("command")
	}
	rt.cmd = args[0]
	fsname := fmt.Sprint(modeset.Name(), " ", rt.cmd)
	flagset := goes.NewFlagSet(fsname)
	flagset.Struct(&rt.flags)
	if HaveFibs {
		flagset.StringVar(&rt.flags.fib, "fib", "",
			"A comma separated list of FIB IDs.")
	}
	if xexec.CanJail {
		flagset.StringVar(&rt.flags.jail, "j", "",
			"Run inside named jail.")
	}
	if rt.cmd == "delete" || rt.cmd == "get" {
		flagset.Struct(&rt.flags.gw)
	}
	flagset.Label = "ROUTE-OP"
	err = flagset.Parse(args[1:], `
usage: ROUTE-OP [-flags] [<destination> [[options] <gateway> [mask]]]
Perform route mangement command.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	args = flagset.Args()

	if len(rt.flags.jail) > 0 {
		if err = xexec.Jail(ctx, rt.flags.jail); err != nil {
			return err
		}
	}

	if len(rt.flags.fib) > 0 {
		rt.fibs, err = sscanFibs(strings.Split(rt.flags.fib, ","))
		if err != nil {
			return err
		}
	}

	switch rt.cmd {
	case "flush":
		return rt.flush(ctx, args)
	case "monitor":
		return rt.monitor(ctx, args)
	}

	if rt.rc, err = resolv_conf.New(); err != nil {
		return err
	}
	xdns.TLSConfig.InsecureSkipVerify = rt.rc.Options.Bool["skip"]
	rt.r = xdns.NewResolver(rt.rc.Nameservers...)

	dst, gw, err := rt.parse(ctx, args)
	if err != nil {
		return err
	}

	for _, fib := range rt.fibs {
		if nrt, e := rt.req(ctx, fib, dst, gw); e != nil {
			if fib >= 0 {
				err = fmt.Errorf("fib[%d]: %w", fib, e)
			} else {
				err = e
			}
			break
		} else if rt.cmd == "get" {
			show(ctx, nrt)
		}
	}
	return err
}

func (rt *route) flush(ctx context.Context, args []string) error {
	return xerrors.FIXME("tbd")
}

func (rt *route) monitor(ctx context.Context, args []string) error {
	return xerrors.FIXME("tbd")
}

func isNumericAddr(s string) bool {
	r := []rune(s)[0]
	return unicode.IsNumber(r) || r == ':'
}

func sscanFibs(args []string) ([]int, error) {
	if !HaveFibs {
		return []int{-1}, nil
	}
	fibs := make([]int, len(args))
	for i, arg := range args {
		if _, err := fmt.Sscan(arg, &fibs[i]); err != nil {
			return fibs, fmt.Errorf("fib[%d]: %w", i, err)
		}
	}
	return fibs, nil
}

func show(ctx context.Context, nrt netrt.Rt) {
	dstip := nrt.Dst()
	gwip := nrt.GW()
	line := nrt.Line()
	if !dstip.IsValid() {
		return
	}
	fmt.Print(dstip)
	if n := nrt.Bits(); n > 0 {
		fmt.Print("/", n)
	}
	fmt.Print("->")
	if gwip.IsValid() {
		fmt.Print(gwip)
	} else if ha := nrt.HA(); len(ha) > 0 {
		s := strings.Replace(ha.String(), ":", ".", -1)
		fmt.Print(s)
	} else if nif, err := netif.Indexed(ctx, line); err == nil {
		fmt.Print(nif.Name)
	} else {
		fmt.Print("line#", line)
	}
	fmt.Println()
}
