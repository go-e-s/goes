// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package dig

import (
	"net/netip"
	"path/filepath"
	"slices"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xdg"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
)

type Flags struct {
	Bind         netip.AddrPort    `flag:"b" usage:"Query source IP address[:port]."`
	Class        xdnsmessage.Class `flag:"c" usage:"Query class {in, ch, hs}."`
	BatchFile    string            `flag:"f" usage:"Query batch file."`
	QuerySigFile string            `flag:"k" usage:"Query signature file."`
	OptRC        string            `flag:"o" usage:"Options configuration file."`
	QueryName    string            `flag:"q" usage:"Query name instead of positional parameter."`
	NoRC         bool              `flag:"r" usage:"Don't load options configuration file."`
	Type         xdnsmessage.Type  `flag:"t" usage:"Query type {a, aaaa, any, mx, ...}."`
	MicroSecs    bool              `flag:"u" usage:"Print time in microseconds instead of milliseconds."`
	PrintVersion bool              `flag:"v" usage:"Print version then exit."`
	QueryAddress netip.Addr        `flag:"x" usage:"Query address instead of positional parameter."`
	Tsig         string            `flag:"y" usage:[hmac:]name:key query signature."`
}

func (flags *Flags) parse(args []string) (rem, nss []string, err error) {
	flags.Bind = netip.AddrPortFrom(netip.IPv4Unspecified(), 0)
	flags.Class = xdnsmessage.ClassINET
	flags.OptRC = filepath.Join(xdg.ConfigHome(), ".digrc")
	flags.Type = xdnsmessage.TypeA
	flags.QueryAddress = netip.IPv4Unspecified()

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(flags)
	for args = args[1:]; true; args = args[1:] {
		if len(args) == 0 {
			err = xerrors.Incomplete("host")
			return
		} else if strings.HasPrefix(args[0], "@") {
			nss = append(nss, strings.TrimPrefix(args[0], "@"))
		} else {
			break
		}
	}
	err = flagset.Parse(args, `
usage: dig [-flag] [@server] [class] [type] [+option] \
	host [@server] [class] [type] [+option] \
	[[-flag] host [@server] [+option]]...
Mimic BIND9's DNS lookup utility.

`, flagset, `
SERVER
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

CLASS
    in	Internet (default)
    ch	Chaosnet
    hs	Hesiod

TYPE
    a	Address
    aaaa
    	IPv6 Address
    *, any
    	All records
    ixfr=version
	Incremental zone transfer
    mx	Mail Exchange
    ns	Name Server
    soa	Start of Authority

    See <https://en.wikipedia.org/wiki/List_of_DNS_record_types>
`)
	if err == nil {
		rem = flagset.Args()
	}
	return
}

func (flags *Flags) tsig() (hmac, name, secret string, err error) {
	switch strings.Count(flags.Tsig, ":") {
	case 1:
		i := strings.Index(flags.Tsig, ":")
		hmac = "md5"
		name = flags.Tsig[:i]
		secret = flags.Tsig[i+1:]
	case 2:
		i := strings.Index(flags.Tsig, ":")
		hmac = flags.Tsig[:i]
		if slices.Index(hmacs, hmac) < 0 {
			err = xerrors.Invalid(hmac)
		} else {
			s := flags.Tsig[i+1:]
			j := strings.Index(s, ":")
			name = s[:j]
			secret = s[j+1:]
		}
	default:
		err = xerrors.Incomplete("y")
	}
	return
}
