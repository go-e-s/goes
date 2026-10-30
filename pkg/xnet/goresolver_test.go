// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xnet

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
)

func TestGoLookupAddrPort(t *testing.T) {
	const domainPort = 53
	v4loopback := netip.MustParseAddr("127.0.0.1")
	v46loopback := netip.MustParseAddr("::ffff:127.0.0.1")
	v6loopback := netip.IPv6Loopback()
	v4domain := netip.AddrPortFrom(v4loopback, domainPort)
	v46domain := netip.AddrPortFrom(v46loopback, domainPort)
	v6domain := netip.AddrPortFrom(v6loopback, domainPort)

	ctx := context.Background()
	for i, x := range []struct {
		ip, host string
		want     []netip.AddrPort
	}{
		{"ip", "127.0.0.1", []netip.AddrPort{v4domain}},
		{"ip", "127.0.0.1:53", []netip.AddrPort{v4domain}},
		{"ip", "127.0.0.1:domain", []netip.AddrPort{v4domain}},
		{"ip4", "localhost", []netip.AddrPort{v46domain}},
		{"ip4", "localhost:53", []netip.AddrPort{v46domain}},
		{"ip4", "localhost:domain", []netip.AddrPort{v46domain}},
		{"ip", "::1", []netip.AddrPort{v6domain}},
		{"ip6", "[::1]:53", []netip.AddrPort{v6domain}},
		{"ip", "[::1]:domain", []netip.AddrPort{v6domain}},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			got, err := GoLookupAddrPort(ctx,
				x.ip, x.host, domainPort)
			if err != nil {
				t.Error(err)
			} else if len(got) != len(x.want) {
				t.Error(got, "!=", x.want)
			} else {
				for i, ap := range got {
					if ap.Compare(x.want[i]) != 0 {
						t.Error(ap, "!=", x.want[i])
						break
					} else {
						t.Log(ap)
					}
				}
			}
		})
	}
}
