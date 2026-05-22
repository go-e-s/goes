// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const HeredocPattern = `^(\d*)<<(-?)(\\?)(\w+)$`

const (
	indexHeredocAll = iota
	indexHeredocFD
	indexHeredocIndentation
	indexHeredocQuotation
	indexHeredocWord
	sizeHeredoc
)

const indexHeredocText = indexHeredocAll

var ErrHeredoc = errors.New("not heredoc")

var HeredocRegexp = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(HeredocPattern)
})

type Heredoc []string

func MatchHeredoc(s string) (hd Heredoc, ok bool) {
	hd = Heredoc(HeredocRegexp().FindStringSubmatch(s))
	ok = len(hd) == sizeHeredoc
	return
}

func (hd Heredoc) indexed(i int) (s string) {
	if i < len(hd) {
		s = hd[i]
	}
	return
}

func (hd Heredoc) FD() (int, error) {
	s := hd.indexed(indexHeredocFD)
	if len(s) == 0 {
		return 0, nil
	}
	fd, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		fd = -1
	}
	return int(fd), err
}

func (hd Heredoc) Format(w fmt.State, verb rune) {
	fd, _ := hd.FD()
	fmt.Fprint(w, fd, "<<", hd.Indentation(), hd.Quotation(), hd.Word())
}

func (hd Heredoc) Indentation() string {
	return hd.indexed(indexHeredocIndentation)
}

func (hd Heredoc) IsIndented() bool {
	return hd.Indentation() == "-"
}

func (hd Heredoc) IsQuoted() bool {
	return hd.Quotation() == "\\"
}

func (hd Heredoc) Quotation() string {
	return hd.indexed(indexHeredocQuotation)
}

// Input until [Heredoc.Word].
// The scanned, and possibly unindented, text is returned by [Heredoc.Text].
func (hd Heredoc) Scan(ctx context.Context, input *Input) error {
	if len(hd) != sizeHeredoc {
		return ErrHeredoc
	}
	sb := new(strings.Builder)
	untab := hd.IsIndented()
	delim := hd.Word()
	for {
		s, err := input.Prompt(ctx, "heredoc> ")
		if err != nil {
			return err
		}
		if s == delim {
			break
		}
		if untab {
			s = strings.TrimLeft(s, "\t")
		}
		sb.WriteString(s)
		sb.WriteRune('\n')
	}
	hd[indexHeredocText] = sb.String()
	return nil
}

func (hd Heredoc) Text() string {
	return hd.indexed(indexHeredocText)
}

func (hd Heredoc) Word() string {
	return hd.indexed(indexHeredocWord)
}
