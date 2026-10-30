// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package hosts

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"testing"
)

func IPv4Loopback() netip.Addr {
	return netip.MustParseAddr("127.0.0.1")
}

func IPv4Broadcast() netip.Addr {
	return netip.MustParseAddr("255.255.255.255")
}

var HostsTests = []struct {
	input string
	addrs AddrsNamed
	names NamesAt
}{
	{`
##
# Host Database
#
# localhost is used to configure the loopback interface
# when the system is booting.  Do not change this entry.
##
127.0.0.1	localhost
255.255.255.255	broadcast
::1             localhost
127.0.0.1	kubernetes.docker.internal
# End of section
`, AddrsNamed{
		"localhost": []netip.Addr{IPv4Loopback(), netip.IPv6Loopback()},
		"broadcast": []netip.Addr{IPv4Broadcast()},
	}, NamesAt{
		IPv4Loopback(): []string{"localhost",
			"kubernetes.docker.internal"},
		IPv4Broadcast(): []string{"broadcast"},
	}},
}

func TestHosts(t *testing.T) {
	for i, ut := range HostsTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			addrs, names, err := New(ut.input)
			if err != nil {
				if ut.addrs != nil {
					t.Error(err)
				}
			} else if ut.addrs == nil {
				t.Error("missed error")
			} else if err = addrs.validate(ut.addrs); err != nil {
				t.Error(err)
			} else if err = names.validate(ut.names); err != nil {
				t.Error(err)
			}
		})
	}
}

func (addrs AddrsNamed) validate(want AddrsNamed) (err error) {
	maps.All(want)(func(name string, want []netip.Addr) bool {
		if got, ok := addrs[name]; !ok {
			err = fmt.Errorf("missing: %s", name)
			return false
		} else if !slices.Equal(got, want) {
			err = fmt.Errorf("%s: %v\nvs. %v", name, got, want)
			return false
		}
		return true
	})
	return
}

func (names NamesAt) validate(want NamesAt) (err error) {
	maps.All(want)(func(addr netip.Addr, want []string) bool {
		if got, ok := names[addr]; !ok {
			err = fmt.Errorf("missing: %s", addr)
			return false
		} else if !slices.Equal(got, want) {
			err = fmt.Errorf("%v: %v\nvs. %v", addr, got, want)
			return false
		}
		return true
	})
	return
}
