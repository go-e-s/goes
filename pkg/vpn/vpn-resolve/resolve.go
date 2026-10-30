// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_resolve

import (
	"context"
	"net"
	"net/netip"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

const RetryInterval = time.Second

var Resolver = net.Resolver{
	PreferGo: true,
}

func Addr(ctx context.Context, hn string) (netip.Addr, error) {
	var z netip.Addr
	if addr, err := netip.ParseAddr(hn); err == nil {
		return addr, err
	}
	ips, err := WaitForIt(ctx, "ip", hn, 10*time.Second)
	if err != nil {
		return z, err
	}
	if len(ips) == 0 {
		return z, xerrors.Invalid(hn)
	}
	addr, ok := netip.AddrFromSlice(ips[0])
	if !ok {
		return z, xerrors.Invalid(hn)
	}
	return addr, nil
}

func WaitForIt(ctx context.Context, nw, hn string, l time.Duration) (
	[]net.IP, error,
) {
	for begin := time.Now(); ; {
		ips, err := Resolver.LookupIP(ctx, nw, hn)
		if err == nil || time.Now().Sub(begin) > l {
			return ips, err
		}
		select {
		case <-ctx.Done():
			return ips, ctx.Err()
		case <-time.After(RetryInterval):
			goes.Trace.Println("retry", hn)
		}
	}
}
