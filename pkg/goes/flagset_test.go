// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package goes

import (
	"flag"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
)

func TestFlagSetStruct(t *testing.T) {
	want := strings.Split(`
  -a value
	address (default 127.0.0.1)
  -ap value
	address:port (default 127.0.0.1:53)
  -b	boolean
  -c value
	DNS class. (default IN)
  -d duration
	Limit (default 3s)
  -i int
	This is an int. (default 1)
  -i64 int
	This is an int64. (default 123)
  -s string
  	This is a string. (default "hello")
  -t value
	DNS type. (default A)
  -u uint
	This is an uint. (default 456)
  -u64 uint
	This is an uint64. (default 789)
`[1:], "\n")
	IPv4Loopback := netip.AddrFrom4([4]byte{127, 0, 0, 1})
	sb := new(strings.Builder)
	flags := struct {
		A   netip.Addr        `flag:"a" usage:"address"`
		AP  netip.AddrPort    `flag:"ap" usage:"address:port"`
		B   bool              `flag:"b" usage:"boolean"`
		C   xdnsmessage.Class `flag:"c" usage:"DNS class."`
		D   time.Duration     `flag:"d" usage:"Limit"`
		I   int               `flag:"i" usage:"This is an int."`
		I64 int64             `flag:"i64" usage:"This is an int64."`
		S   string            `flag:"s" usage:"This is a string."`
		T   xdnsmessage.Type  `flag:"t" usage:"DNS type."`
		U   uint              `flag:"u" usage:"This is an uint."`
		U64 uint64            `flag:"u64" usage:"This is an uint64."`
	}{
		A:   IPv4Loopback,
		AP:  netip.AddrPortFrom(IPv4Loopback, 53),
		C:   xdnsmessage.ClassINET,
		D:   3 * time.Second,
		I:   1,
		I64: 123,
		S:   "hello",
		T:   xdnsmessage.TypeA,
		U:   456,
		U64: 789,
	}
	flagset := &FlagSet{
		FlagSet: flag.NewFlagSet("struct", flag.ContinueOnError),
	}
	flagset.Struct(&flags)
	flagset.SetOutput(sb)
	flagset.PrintDefaults()
	s := sb.String()
	got := strings.Split(s, "\n")
	for i := range got {
		if len(want) < i {
			t.Fatalf("%d: %q", i, got[i])
		} else {
			gs := strings.TrimSpace(got[i])
			ws := strings.TrimSpace(want[i])
			if gs != ws {
				t.Fatalf("%d: %q != %q", i, gs, ws)
			}
		}
	}
	if testing.Verbose() {
		t.Log("\n" + s)
	}
}
