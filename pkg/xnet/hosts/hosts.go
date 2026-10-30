// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Package resolv-conf parses /etc/hosts file or text.
package hosts

import (
	"bufio"
	"io"
	"net/netip"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

type AddrsNamed map[string][]netip.Addr
type NamesAt map[netip.Addr][]string

var File = func() string {
	return "/etc/hosts"
}

func New(s string) (AddrsNamed, NamesAt, error) {
	var r io.Reader
	addrs := make(AddrsNamed)
	names := make(NamesAt)
	if len(s) == 0 {
		if f, err := os.Open(File()); err != nil {
			return addrs, names, err
		} else {
			defer f.Close()
			r = f
		}
	} else if fi, err := os.Stat(s); err == nil && !fi.IsDir() {
		if f, err := os.Open(File()); err != nil {
			return addrs, names, err
		} else {
			defer f.Close()
			r = f
		}
	} else {
		r = strings.NewReader(s)
	}
	sc := bufio.NewScanner(r)
	for lno := 1; sc.Scan(); lno++ {
		line := strings.TrimSpace(sc.Text())
		args := strings.Fields(line)
		if len(args) < 2 {
			continue
		}
		addr, err := netip.ParseAddr(args[0])
		if err != nil {
			continue
		}
		for _, name := range args[1:] {
			c, _ := utf8.DecodeRuneInString(name)
			if !unicode.IsLetter(c) {
				break
			}
			addrs[name] = append(addrs[name], addr)
			names[addr] = append(names[addr], name)
		}
	}
	return addrs, names, sc.Err()
}
