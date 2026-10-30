// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package ifconfig

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/netif"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xslices"
)

var inets = []string{"inet", "inet6"}

func Feature(ctx context.Context, args []string) error {
	var pat *regexp.Regexp

	nifs, err := netif.List(ctx)
	if err != nil {
		return err
	}

	var flags struct {
		ListCloneable  bool   `flag:"C" usage:"List cloneable devices."`
		LifetimeOffset bool   `flag:"L" usage:"Display IPv6 address lifetime as offset."`
		Pattern        string `flag:"X" usage:"Pattern match interface name."`
		ListAll        bool   `flag:"a" usage:"Display all (implied unless -d, -u, -X)."`
		ListDown       bool   `flag:"d" usage:"Only display down interfaces."`
		ListAvailable  bool   `flag:"l" usage:"List available interfaces."`
		ListMedia      bool   `flag:"m" usage:"Display all supported media."`
		ListRouteRefs  bool   `flag:"r" usage:"Display route references."`
		ListUp         bool   `flag:"u" usage:"Only display up interfaces."`
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "IFCONFIG"
	flagset.CompleteParm = func([]string) []string {
		if len(args) > 1 {
			return nil
		}
		var s string
		if len(args) == 1 {
			s = args[0]
		}
		namecap := len(nifs) + len(netif.Cloneable)
		names := make([]string, len(nifs), namecap)
		for i, nif := range nifs {
			names[i] = nif.Name
		}
		names = append(names, netif.Cloneable...)
		c := xslices.Match(names, strings.HasPrefix, s)
		sort.Strings(c)
		return c
	}
	err = flagset.Parse(args[1:], `
usage: IFCONFIG [flags]... [parameters]...
This emulates the Unix net-tools command to configure and display network
interface parameters.

  IFCONFIG [modifiers] [filter]
	Display parameters of matching interfaces.

  IFCONFIG <ifname> <prefix> [command] [parameter]...
	Add or delete a network prefix.

  IFCONFIG <ifname> <address> <destination> [command] [parameters]
	Add or delete a point-to-point address.

  IFCONFIG <filter> [<parameter>]...
	Configure link parameters of matching interfaces.

  IFCONFIG <device|ifname> create [parameter]...
	Create the specified network pseudo-device with given name or
	auto-named with cloneable device prefix.

  IFCONFIG <ifname> destroy
	Destroy the named pseudo-device.

  IFCONFIG -C
	List cloneable devices.

  IFCONFIG -l <filter>
	List matching interfaces.

Flags:

`, flagset, `
Filters: { -a, -d, -u, -X <pattern, <family>, <ifname> }

Modifiers: { -L, -m, -r, -v }

Commands:
`, netif.AddressCommands, `
Parameters:
`, netif.AddressParameters, netif.ConfigParameters, netif.CreateParameters)
	if err != nil {
		return err
	}

	args = flag.Args()

	if len(flags.Pattern) > 0 {
		if pat, err = regexp.Compile(flags.Pattern); err != nil {
			return err
		}
	}

	switch {
	case flags.ListCloneable:
		var sep string
		for _, dev := range netif.Cloneable {
			fmt.Print(sep, dev)
			sep = " "
		}
		if len(sep) > 0 {
			fmt.Println()
		}
		return nil
	case flags.ListAvailable:
		var sep string
		for _, nif := range nifs {
			isup := (nif.Flags & net.FlagUp) == net.FlagUp
			if (flags.ListDown && !isup) ||
				(flags.ListUp && isup) ||
				(!flags.ListDown && !flags.ListUp) {
				// FIXME family filter
				fmt.Print(sep, nif.Name)
				sep = " "
			}
		}
		if len(sep) > 0 {
			fmt.Println()
		}
		return nil
	case flags.ListAll || len(args) == 0:
		switch {
		case flags.ListDown:
			for _, nif := range nifs {
				if pat == nil || pat.MatchString(nif.Name) {
					if nif.Flags&net.FlagUp == 0 {
						fmt.Print(nif)
					}
				}
			}
		case flags.ListUp:
			for _, nif := range nifs {
				if pat == nil || pat.MatchString(nif.Name) {
					if nif.Flags&net.FlagUp == net.FlagUp {
						fmt.Print(nif)
					}
				}
			}
		case pat != nil:
			for _, nif := range nifs {
				if pat.MatchString(nif.Name) {
					fmt.Print(nif)
				}
			}
		default:
			for _, nif := range nifs {
				fmt.Print(nif)
			}
		}
		return nil
	case pat != nil:
		for _, nif := range nifs {
			if pat.MatchString(nif.Name) {
				err = nif.Config(ctx, args[1:]...)
				if err != nil {
					return err
				}
			}
		}
		return err
	case len(args) > 1 && args[1] == "create":
		nif, err := netif.Create(ctx, args[0], args[2:]...)
		if err == nil {
			fmt.Println(nif.Name)
		}
		return err
	}

	nif := new(netif.NetIf)
	if _, err = fmt.Sscan(args[0], &nif.Index); err != nil {
		nif.Name = args[0]
	}
	if err = nif.Refresh(ctx); err != nil {
		return err
	}

	args = args[1:]
	if len(args) == 0 {
		fmt.Print(nif)
		return nil
	}
	if args[0] == "destroy" {
		return nif.Destroy(ctx)
	}
	if slices.Index(inets, args[0]) >= 0 ||
		unicode.IsNumber([]rune(args[0])[0]) {
		args, err = ifconfigAddr(ctx, nif, args)
	}
	if err == nil && len(args) > 0 {
		err = nif.Config(ctx, args...)
	}
	return err
}

func ifconfigAddr(ctx context.Context, nif *netif.NetIf, args []string) (
	[]string, error,
) {
	var (
		prefix netip.Prefix
		addr,
		dest netip.Addr
		bits  int
		parms []string
		err   error
	)
	if slices.Index(inets, args[0]) >= 0 {
		args = args[1:]
	}
	if len(args) == 0 {
		return args, xerrors.Incomplete("address")
	}
	slash := strings.IndexRune(args[0], '/')
	percent := strings.IndexRune(args[0], '%')
	switch {
	case 0 < slash && slash < percent:
		prefix, err = netip.ParsePrefix(args[0][:percent])
		if err != nil {
			return args, err
		}
		addr = prefix.Addr().WithZone(args[0][percent+1:])
		bits = prefix.Bits()
	case 0 < percent && percent < slash:
		addr, err = netip.ParseAddr(args[0][:slash])
		if err != nil {
			return args, err
		}
		_, err = fmt.Sscan(args[0][slash+1:], &bits)
		if err != nil {
			return args, err
		}
	case slash < 0:
		addr, err = netip.ParseAddr(args[0][:slash])
		if err != nil {
			return args, err
		}
		if addr.Is4() {
			bits = 32
		} else if addr.Is6() {
			bits = 128
		} else {
			return args, xerrors.Invalid("address", args[0])
		}
	}
	if args = args[1:]; len(args) > 0 {
		if (nif.Flags & net.FlagPointToPoint) != 0 {
			dest, err = netip.ParseAddr(args[0])
			if err == nil {
				args = args[1:]
			}
		}
	}
	for len(args) > 0 {
		switch args[0] {
		case "add", "alias":
			return args[1:],
				nif.Add(ctx, addr, dest, bits, parms...)
		case "del", "delete", "-alias":
			return args[1:],
				nif.Del(ctx, addr, dest, bits, parms...)
		case "change":
			return args[1:],
				nif.Change(ctx, addr, dest, bits, parms...)
		case "replace":
			return args[1:],
				nif.Replace(ctx, addr, dest, bits, parms...)
		default:
			parms = append(parms, args[0])
			args = args[1:]
		}
	}
	return args, nif.Add(ctx, addr, dest, bits, parms...)
}
