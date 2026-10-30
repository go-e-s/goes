// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2024-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package dig

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
)

const OptionUsage = `
OPTION
    ++  Delineate query.

    +[no[-]]aaflag
	Query with AA (Authoritative Answer) flag. (default false)

    +[no[-]]additional
	Print additional section of reply. (default true)

    +[no[-]]adflag
	Query with the AD (authentic data) flag.

    +[no[-]]all
	Sets or clears all section display flags.

    +[no[-]]answer
	Print answer section of reply. (default true)

    +[no[-]]authority
	Print authority section of reply. (default true)

    +bufsize[=bytes]
	EDNS0 advertised UDP message buffer size. (default 0)

    +[no[-]]cd
	Query with CD (Checking Disabled) flag. (default false)

    +[no[-]]cmd
	Print an  initial comment identifying the program version
	and the query options. (default true)

    +[no[-]]comments
	Print comments with information about the packet header and OPT
	pseudosection; and the names of the response section. (default true)

    +[no[-]]question
	Print question section of reply. (default true)

    +[no[-]]recurse
	Set RD (recursion desired) query flag. (default true)

    +[no[-]]short
	Print terse answer to query.

    +[no[-]]stats
	Print query statistics. (default true)

    +timeout=T
	Cancel query after T seconds. (default 5, min 1)
`

type Options map[string]string

func makeOptions() Options {
	return Options{
		"additional": "",
		"answer":     "",
		"authority":  "",
		"cmd":        "",
		"comments":   "",
		"question":   "",
		"stats":      "",
		"timeout":    "5",
	}
}

func (o Options) Format(w fmt.State, verb rune) {
	var sep string
	for _, k := range slices.Sorted(maps.Keys(o)) {
		fmt.Fprint(w, sep)
		sep = " "
		fmt.Fprint(w, "+", k)
		if s, ok := o[k]; ok && len(s) > 0 {
			fmt.Fprint(w, "=", s)
		}
	}
}

func (o Options) has(key string) bool {
	_, ok := o[key]
	return ok
}

func (o Options) parse(args []string) ([]string, error) {
	var err error
	for ; len(args) != 0 &&
		strings.HasPrefix(args[0], "+"); args = args[1:] {
		s := strings.TrimLeft(args[0], "+")
		if len(s) == 0 {
			break
		} else if s == "noall" || s == "no-all" {
			delete(o, "additional")
			delete(o, "answer")
			delete(o, "authority")
			delete(o, "cmd")
			delete(o, "comments")
			delete(o, "question")
			delete(o, "stats")
		} else if s == "all" || s == "all" {
			o["additional"] = ""
			o["answer"] = ""
			o["authority"] = ""
			o["cmd"] = ""
			o["comments"] = ""
			o["question"] = ""
			o["stats"] = ""
		} else if strings.HasPrefix(s, "no-") {
			delete(o, strings.TrimPrefix(s, "no-"))
		} else if strings.HasPrefix(s, "no") {
			delete(o, strings.TrimPrefix(s, "no"))
		} else if s == "https" {
			o["https"] = "/dns-query"
		} else {
			var key, val string
			if i := strings.Index(s, "="); i > 0 {
				key = s[:i]
				val = s[i+1:]
			} else {
				key = s
			}
			o[key] = val
		}
	}
	return args, err
}

func (o Options) rc(fn string) error {
	f, err := os.Open(fn)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for err == nil && sc.Scan() {
		line := sc.Text()
		if len(line) == 0 ||
			strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, ";") {
			continue
		}
		args := strings.Fields(line)
		for err == nil && len(args) > 0 &&
			strings.HasPrefix(args[0], "+") {
			args, err = o.parse(args)
		}
	}
	return err
}

func (o Options) uintValue(key string) (uint, bool) {
	s, ok := o[key]
	if ok {
		if u, err := strconv.ParseUint(s, 10, 0); err == nil {
			return uint(u), ok
		}
	}
	return 0, false
}
