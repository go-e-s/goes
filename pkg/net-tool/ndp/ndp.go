// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package ndp

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/netif"
	"github.com/platinasystems/goes/v2/pkg/netrt"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

type ndp struct {
	Interval                 int    `flag:"A" usage:"Repeat show interval (seconds)."`
	Harmonize                bool   `flag:"H" usage:"Harmonize routing and neighbor tables."`
	DefIf                    string `flag:"I" usage:"Set, “show” or “delete” default interface."`
	FlushPrefixes            bool   `flag:"P" usage:"Flush all the entries in the prefix list."`
	FlushRouters             bool   `flag:"R" usage:"Flush all the entries in the default router list."`
	ShowCurrent              bool   `flag:"a" usage:"Show current entries."`
	EraseAll                 bool   `flag:"c" usage:"Erase all entries."`
	Remove                   string `flag:"d" usage:"Delete specified entry."`
	File                     string `flag:"f" usage:"Table configuration file."`
	IfInfo                   string `flag:"i" usage:"View information for the specified interface."`
	ShowReachability         bool   `flag:"l" usage:"Show link-layer reachability information."`
	Numeric                  bool   `flag:"n" usage:"Don't resolve numeric addresses to hostnames."`
	ShowPrefixes             bool   `flag:"p" usage:"Show prefix list."`
	ShowRouters              bool   `flag:"r" usage:"Show default router list."`
	Set                      bool   `flag:"s" usage:"Register an NDP entry for a node."`
	ShowTimestamps           bool   `flag:"t" usage:"Show timestamp for each entry."`
	ShowExtendedReachability bool   `flag:"x" usage:"Show extended link-layer reachability information."`
	ShowCryptoAddr           bool   `flag:"w" usage:"Show node's cryptographically generated address."`

	rc *resolv_conf.ResolvConf
	r  *net.Resolver
}

func Feature(ctx context.Context, args []string) error {
	var ndp ndp
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "NDP"
	flagset.Struct(&ndp)
	err := flagset.Parse(args[1:], `
usage: NDP [-flags] [args]
Control/diagnose IPv6 neighbor discovery protocol

`, flagset)
	if err != nil {
		return err
	}

	if ndp.rc, err = resolv_conf.New(); err != nil {
		return err
	}
	xdns.TLSConfig.InsecureSkipVerify = ndp.rc.Options.Bool["skip"]
	ndp.r = xdns.NewResolver(ndp.rc.Nameservers...)

	args = flagset.Args()
	switch {
	case len(ndp.File) > 0:
		err = ndp.script()
	case ndp.ShowCurrent || ndp.EraseAll:
		_, err = ndp.dump(ctx)
	case len(ndp.Remove) > 0:
		err = ndp.remove()
	case len(ndp.IfInfo) > 0:
		err = ndp.ifinfo(ctx, ndp.IfInfo)
	case len(ndp.DefIf) > 0:
		err = ndp.defif()
	case ndp.ShowPrefixes:
		err = ndp.showPrefixes()
	case ndp.ShowRouters:
		err = ndp.showRouters()
	case ndp.Set:
		err = ndp.set()
	case ndp.Harmonize:
		err = ndp.harmonize()
	case ndp.FlushPrefixes || ndp.FlushRouters:
		err = ndp.flush()
	default:
		if len(args) == 0 {
			err = xerrors.Incomplete("host")
		} else if ss, err := ndp.r.LookupHost(ctx, args[0]); err != nil {
			return err
		} else {
			var as []netip.Addr
			for _, s := range ss {
				if a, err := netip.ParseAddr(s); err == nil {
					as = append(as, a)
				}
			}
			_, err = ndp.dump(ctx, as...)
		}
	}
	return err
}

func (ndp *ndp) dump(ctx context.Context, match ...netip.Addr) (int, error) {
	const heading = `
Neighbor                                Linklayer Address  Netif Expire    St Flgs Prbs`
	ismatch := func(netip.Addr) bool { return true }
	if len(match) > 0 {
		ismatch = func(dst netip.Addr) bool {
			for _, addr := range match {
				if addr.Compare(dst) == 0 {
					return true
				}
			}
			return false
		}
	}
	nifs := make(map[int]*netif.NetIf)
	nder, err := netrt.Neighbors(ctx, xnet.AF_INET6)
	if err != nil {
		return 0, xerrors.Mark(err)
	}
	defer nder.Close()
	if !ndp.ShowTimestamps {
		fmt.Println(heading[1:])
	}
	count := 0
	nd, err := nder.NextNd(ctx)
	for ; ctx.Err() == nil && err == nil && nd != nil; nd, err =
		nder.NextNd(ctx) {
		utc := time.Now().UTC()
		dst := nd.Dst()
		if !ismatch(dst) || dst.IsLoopback() {
			continue
		}
		i := nd.Line()
		if i <= 0 {
			i = nd.Index()
		}
		nif, ok := nifs[i]
		if !ok {
			nif, err = xerrors.MarkResult(netif.Indexed(ctx, i))
			if err != nil {
				break
			} else if len(nif.Name) == 0 {
				continue
			}
			nifs[i] = nif
		}
		if dst.IsLinkLocalUnicast() {
			dst = dst.WithZone(nif.Name)
		}
		name := dst.String()
		if !ndp.Numeric {
			l, err := net.LookupAddr(name)
			if err == nil && len(l) > 0 {
				name = l[0]
			}
		}
		if ndp.ShowTimestamps {
			fmt.Print(utc.Format("15:04:05.000000"), " ")
		}
		fmt.Printf("%-39s ", name)
		ha := nd.HA()
		if len(ha) > 0 {
			fmt.Printf("%-17v ", ha)
		} else {
			fmt.Printf("%-17v ", "(incomplete)")
		}
		fmt.Printf("%6.6s ", nif.Name)
		if expire := nd.Expire(); expire == 0 {
			fmt.Printf("permanent ")
		} else if epoch := int(utc.Unix()); expire <= epoch {
			fmt.Printf("expired   ")
		} else {
			fmt.Printf("%9d ", expire-epoch)
		}
		fmt.Print(ndpState(nd.State()), "  ")
		fmt.Printf("%4s ", ndpFlags(nd.Flags()))
		if v, ok := nd.(netrt.Probes); ok {
			if prbs := v.Probes(); prbs != 0 {
				fmt.Printf("%4d", prbs)
			}
		}
		fmt.Println()
		count += 1
	}
	return count, err
}

func (ndp *ndp) defif() error {
	return xerrors.Unsupported("default-interface")
}

func (ndp *ndp) flush() error {
	return xerrors.Unsupported("flush")
}

func (ndp *ndp) harmonize() error {
	return xerrors.Unsupported("harmonize")
}

func (ndp *ndp) ifinfo(ctx context.Context, ifname string) error {
	fmt.Printf("linkmtu=%d, ", 1500)
	fmt.Printf("curhlim=%d, ", 0)
	fmt.Printf("basereachable=%v, ", 0*time.Microsecond)
	fmt.Printf("reachable=%v, ", 0*time.Microsecond)
	fmt.Printf("retrans=%v\n", 0*time.Microsecond)
	fmt.Printf("Flags: %#x %v\n", 0, "FIXME")
	return nil
}

func (ndp *ndp) remove() error {
	return xerrors.Unsupported("remove")
}

func (ndp *ndp) showPrefixes() error {
	return xerrors.Unsupported("show-prefixes")
}

func (ndp *ndp) showRouters() error {
	return xerrors.Unsupported("show-routers")
}

func (ndp *ndp) script() error {
	return xerrors.Unsupported("script")
}

func (ndp *ndp) set() error {
	return xerrors.Unsupported("set")
}
