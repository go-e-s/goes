// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Parse /etc/resolv.conf
package resolv_conf

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
)

// Keywords.
const (
	Nameserver = "nameserver"
	Search     = "search"
	Sortlist   = "sortlist"
	Options    = "options"
)

// Options
const (
	Ndots = "ndots"
)

// Environment variables.
const (
	LOCALDOMAIN         = "LOCALDOMAIN"
	RES_OPTIONS         = "RES_OPTIONS"
	RESOLV_WRAPPER_CONF = "RESOLV_WRAPPER_CONF"
)

// Returns "/etc/resolv.conf" or, if specified,
// the contents of [RESOLV_WRAPPER_CONF].
//
// See https://cwrap.org/resolv_wrapper.html
var File = func() string {
	fn := "/etc/resolv.conf"
	if s, ok := LookupEnv(RESOLV_WRAPPER_CONF); ok {
		fn = s
	}
	return fn
}

var LookupEnv = os.LookupEnv

var LocalhostAddrs = func() []string {
	addrs, err := net.LookupHost("localhost")
	if err != nil {
		addrs = []string{"127.0.0.1", "::1"}
	}
	return addrs
}

var HostDomainName = func() []string {
	if hn, err := os.Hostname(); err == nil {
		if dot := strings.Index(hn, "."); dot > 0 {
			return []string{hn[dot+1:]}
		}
	}
	return nil
}

type BoolByName map[string]bool
type UintByName map[string]uint

type ResolvConf struct {
	Nameservers,
	Searches,
	Sortlist []string
	Options OptionByName
}

type OptionByName struct {
	Bool BoolByName
	Uint UintByName
}

func Make() *ResolvConf {
	return &ResolvConf{
		Options: OptionByName{
			Bool: make(BoolByName),
			Uint: make(UintByName),
		},
	}
}

// [MakeResolvConf] then [ResolvConf.Scan] contents of [File] before
// processing [ResolvConf.Env] overrides.
func New() (*ResolvConf, error) {
	rc := Make()
	f, err := os.Open(File())
	if err == nil {
		defer f.Close()
		if err = rc.Scan(f); err == nil {
			rc.Env()
		}
	}
	return rc, err
}

// Override Searches and Options with [LOCALDOMAIN] and [RES_OPTIONS].
func (rc *ResolvConf) Env() {
	if s, ok := LookupEnv(LOCALDOMAIN); ok {
		rc.Searches = strings.Fields(s)
	}
	if s, ok := LookupEnv(RES_OPTIONS); ok {
		rc.options(strings.Fields(s))
	}
}

func (rc ResolvConf) FQDN(host string) []string {
	if strings.HasSuffix(host, ".") {
		return []string{host}
	}
	if uint(strings.Count(host, ".")) >= rc.Ndots() ||
		len(rc.Searches) == 0 {
		return []string{host + "."}
	}
	names := make([]string, len(rc.Searches))
	for _, dn := range rc.Searches {
		s := new(strings.Builder)
		s.WriteString(host)
		s.WriteString(".")
		s.WriteString(dn)
		if !strings.HasSuffix(dn, ".") {
			s.WriteString(".")
		}
		names = append(names, s.String())
	}
	return names
}

func (rc ResolvConf) Format(w fmt.State, verb rune) {
	for _, s := range rc.Nameservers {
		fmt.Fprintln(w, Nameserver, s)
	}
	if len(rc.Searches) > 0 {
		fmt.Fprintln(w, Search, strings.Join(rc.Searches, " "))
	}
	if len(rc.Sortlist) > 0 {
		fmt.Fprintln(w, Sortlist, strings.Join(rc.Sortlist, " "))
	}
	if len(rc.Options.Bool) > 0 {
		fmt.Fprint(w, Options)
		for k, _ := range rc.Options.Bool {
			fmt.Fprint(w, " ", k)
		}
		fmt.Fprintln(w)
	}
	if len(rc.Options.Uint) > 0 {
		fmt.Fprint(w, Options)
		for k, v := range rc.Options.Uint {
			fmt.Fprint(w, " ", k, ":", v)
		}
		fmt.Fprintln(w)
	}
}

// This returns [ResolvConf.Options.Uint][[[Ndots]]]
// or 1 if unavailable or out of range (15).
func (rc *ResolvConf) Ndots() uint {
	v, ok := rc.Options.Uint[Ndots]
	if !ok {
		v = 1
	} else if v > 15 {
		v = 15
	}
	return v
}

func (rc *ResolvConf) Parse(s string) error {
	return rc.Scan(strings.NewReader(s))
}

func (rc *ResolvConf) Scan(r io.Reader) error {
	sc := bufio.NewScanner(r)
	for lno := 1; sc.Scan(); lno++ {
		line := strings.TrimSpace(sc.Text())
		args := strings.Fields(line)
		if len(args) < 2 {
			continue
		}
		switch args[0] {
		case Nameserver:
			rc.Nameservers = append(rc.Nameservers, args[1:]...)
		case Search:
			rc.Searches = args[1:]
		case Sortlist:
			rc.Sortlist = args[1:]
		case Options:
			rc.options(args[1:])
		}
	}
	return sc.Err()
}

func (rc *ResolvConf) UnmarshalText(text []byte) error {
	return rc.Scan(bytes.NewReader(text))
}

func (rc *ResolvConf) options(args []string) {
	for _, arg := range args {
		if i := strings.Index(arg, ":"); i > 0 {
			u, err := strconv.ParseUint(arg[i+1:], 10, 32)
			if err != nil {
				continue
			}
			rc.Options.Uint[arg[:i]] = uint(u)
		} else {
			rc.Options.Bool[arg] = true
		}
	}
}

// “host” doesn't have any periods.
func IsUnqualified(host string) bool {
	return strings.IndexRune(host, '.') < 0
}
