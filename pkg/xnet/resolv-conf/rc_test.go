// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package resolv_conf

import (
	"fmt"
	"maps"
	"slices"
	"testing"
)

func init() {
	LookupEnv = skipLookupEnv
}

func skipLookupEnv(string) (string, bool) {
	return "", false
}

var EnvTests = []struct {
	LookupEnv func(string) (string, bool)
	want      *ResolvConf
}{
	{skipLookupEnv, &ResolvConf{}},
	{func(key string) (string, bool) {
		if key == LOCALDOMAIN {
			return "acme.com silly.org", true
		}
		return "", false
	}, &ResolvConf{
		Searches: []string{"acme.com", "silly.org"},
	}},
	{func(key string) (string, bool) {
		if key == RES_OPTIONS {
			return "ndots:3 edns0", true
		}
		return "", false
	}, &ResolvConf{
		Options: OptionByName{
			Bool: BoolByName{
				"edns0": true,
			},
			Uint: UintByName{
				"ndots": 3,
			},
		},
	}},
}

func TestEnv(t *testing.T) {
	for i, ut := range EnvTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			save := LookupEnv
			defer func() { LookupEnv = save }()
			LookupEnv = ut.LookupEnv
			rc := Make()
			rc.Env()
			if err := rc.validate(ut.want); err != nil {
				t.Error(err)
			}
		})
	}
}

var ParseTests = []struct {
	input string
	want  *ResolvConf
}{
	{`# no input`, &ResolvConf{}},
	{`
nameserver https://cloudflare-dns.com/dns-query
search acme.com silly.org
sortlist 130.155.160.0/255.255.240.0 130.155.0.0
options skip-verify
`, &ResolvConf{
		Nameservers: []string{
			"https://cloudflare-dns.com/dns-query",
		},
		Searches: []string{
			"acme.com",
			"silly.org",
		},
		Sortlist: []string{
			"130.155.160.0/255.255.240.0",
			"130.155.0.0",
		},
		Options: OptionByName{
			Bool: BoolByName{
				"skip-verify": true,
			},
		},
	}},
	{`
nameserver https://cloudflare-dns.com/dns-query
search acme.com silly.org
sortlist 130.155.160.0/255.255.240.0 130.155.0.0
`, &ResolvConf{
		Nameservers: []string{
			"https://cloudflare-dns.com/dns-query",
		},
		Searches: []string{
			"acme.com",
			"silly.org",
		},
		Sortlist: []string{
			"130.155.160.0/255.255.240.0",
			"130.155.0.0",
		},
	}},
	{`
nameserver https://cloudflare-dns.com/dns-query
search acme.com silly.org
`, &ResolvConf{
		Nameservers: []string{
			"https://cloudflare-dns.com/dns-query",
		},
		Searches: []string{
			"acme.com",
			"silly.org",
		},
	}},
	{`
nameserver https://cloudflare-dns.com/dns-query
`, &ResolvConf{
		Nameservers: []string{
			"https://cloudflare-dns.com/dns-query",
		},
	}},
	{`
nameserver https://cloudflare-dns.com/dns-query
# search commented out
`, &ResolvConf{
		Nameservers: []string{
			"https://cloudflare-dns.com/dns-query",
		},
	}},
}

func TestParse(t *testing.T) {
	for i, ut := range ParseTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			rc := Make()
			if err := rc.Parse(ut.input); err != nil {
				t.Error(err)
			} else if err = rc.validate(ut.want); err != nil {
				t.Error(err)
			}
		})
	}
}

var NdotsTests = []struct {
	input string
	want  uint
}{
	{`
nameserver 1.1.1.1`, 1},
	{`
nameserver 1.1.1.1
options ndots:3`, 3},
	{`
nameserver 1.1.1.1
options ndots:foo`, 1},
	{`
nameserver 1.1.1.1
options foo ndots:2`, 2},
	{`
nameserver 1.1.1.1
options foo ndots:3 bar`, 3},
	{`
nameserver 1.1.1.1
options foo ndots:99 bar`, 15},
}

func TestNdots(t *testing.T) {
	for i, ut := range NdotsTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			rc := Make()
			if err := rc.Parse(ut.input); err != nil {
				t.Error(err)
			} else if got := rc.Ndots(); got != ut.want {
				t.Error(got, "!=", ut.want)
			}
		})
	}
}

func (rc *ResolvConf) validate(want *ResolvConf) error {
	if !slices.Equal(rc.Nameservers, want.Nameservers) {
		return fmt.Errorf("%s: %v\nvs. %v",
			Nameserver, rc.Nameservers, want.Nameservers)
	}
	if !slices.Equal(rc.Searches, want.Searches) {
		return fmt.Errorf("%s: %v\nvs. %v",
			Search, rc.Searches, want.Searches)
	}
	var err error
	maps.All(want.Options.Bool)(func(key string, want bool) bool {
		if got, ok := rc.Options.Bool[key]; !ok {
			err = fmt.Errorf("missing: %s", key)
			return false
		} else if got != want {
			err = fmt.Errorf("%s: %v\nvs. %v", key, got, want)
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	maps.All(want.Options.Uint)(func(key string, want uint) bool {
		if got, ok := rc.Options.Uint[key]; !ok {
			err = fmt.Errorf("missing: %s", key)
			return false
		} else if got != want {
			err = fmt.Errorf("%s: %v\nvs. %v", key, got, want)
			return false
		}
		return true
	})
	return err
}
