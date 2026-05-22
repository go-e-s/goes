// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type TokenParser struct {
	Tokens []string
	state  string
	token  strings.Builder
}

func (tp *TokenParser) Interrupted(err error) error {
	if tp.state != "" && (errors.Is(err, io.EOF) || errors.Is(err, EOS)) {
		err = xerrors.Incomplete(strconv.Quote(tp.state))
	}
	return err
}

// Returns true if last token is incomplete.
func (tp *TokenParser) Parse(s string) bool {
	var enclosures int
	runes := []rune(s)
	n := len(runes)
loop:
	for i, r := range runes {
	restate:
		switch tp.state {
		case "\n":
			tp.state = ""
			fallthrough
		case "":
			switch r {
			case '#':
				break loop
			case ' ', '\t':
				if tp.token.Len() > 0 {
					tp.appendThenResetToken()
				}
			case '!':
				tp.token.WriteRune(r)
				tp.appendThenResetToken()
			case '\\':
				if i == n-1 {
					if tp.token.Len() > 0 {
						tp.appendThenResetToken()
					}
					tp.state = "\n"
				} else {
					tp.state = "\\"
				}
			case '{', '}':
				if tp.token.Len() > 0 {
					tp.appendThenResetToken()
				}
				tp.token.WriteRune(r)
				tp.appendThenResetToken()
			case ';', '&', '|', '(':
				if tp.token.Len() > 0 {
					tp.appendThenResetToken()
				}
				tp.token.WriteRune(r)
				if i == n-1 {
					tp.appendThenResetToken()
					tp.state = "\n"
				} else {
					tp.state = string(r)
				}
			case '\'', '"', '`', '$', '<', '=':
				tp.token.WriteRune(r)
				tp.state = string(r)
			default:
				tp.token.WriteRune(r)
			}
		case "\\":
			if i > 0 {
				tp.token.WriteRune('\\')
			}
			tp.token.WriteRune(r)
			tp.state = ""
		case ";", "&", "|":
			if tp.state == string(r) {
				tp.token.WriteRune(r)
				tp.appendThenResetToken()
				tp.state = ""
			} else {
				tp.appendThenResetToken()
				tp.state = ""
				goto restate
			}
		case "(":
			tp.token.WriteRune(r)
			switch r {
			case '#':
				break loop
			case '(':
				tp.appendThenResetToken()
				tp.state = "(("
			case ')':
				tp.appendThenResetToken()
				tp.state = ""
			default:
				tp.state = "(*"
			}
		case "(*":
			tp.token.WriteRune(r)
			if r == ')' {
				tp.appendThenResetToken()
				tp.state = ""
			}
		case "((":
			switch r {
			case '#':
				break loop
			case ' ', '\t':
				if tp.token.Len() > 0 {
					tp.appendThenResetToken()
				}
			case ';':
				tp.appendThenResetToken()
				tp.token.WriteRune(r)
				tp.appendThenResetToken()
			case ')':
				if tp.token.Len() > 0 {
					tp.appendThenResetToken()
				}
				tp.token.WriteRune(r)
				tp.state = "(()"
			default:
				tp.token.WriteRune(r)
			}
		case "(()":
			tp.token.WriteRune(r)
			if r == ')' {
				tp.appendThenResetToken()
				tp.state = ""
			}
		case "'", "\"", "`":
			tp.token.WriteRune(r)
			if r == []rune(tp.state)[0] {
				tp.state = ""
			}
		case "$":
			tp.token.WriteRune(r)
			switch r {
			case '\'', '(', '{':
				tp.state += string(r)
				enclosures += 1
			default:
				tp.state = ""
			}
		case "$'":
			tp.token.WriteRune(r)
			if r == '\'' {
				tp.state = ""
			}
		case "$(":
			tp.token.WriteRune(r)
			if r == '(' {
				tp.state = "$(("
			} else {
				tp.state = "$(*"
			}
		case "$(*":
			tp.token.WriteRune(r)
			if r == ')' {
				tp.state = ""
			}
		case "$((":
			tp.token.WriteRune(r)
			if r == ')' {
				tp.state = "$(()"
			}
		case "$(()":
			tp.token.WriteRune(r)
			if r == ')' {
				tp.state = ""
			} else {
				tp.state = "$(("
			}
		case "${":
			tp.token.WriteRune(r)
			switch r {
			case '{':
				enclosures += 1
			case '}':
				if enclosures -= 1; enclosures <= 0 {
					tp.state = ""
				}
			}
		case "<", "=":
			if r == '(' {
				tp.token.WriteRune(r)
				tp.state += "("
			} else {
				tp.state = ""
				goto restate
			}
		case "<(", "=(":
			tp.token.WriteRune(r)
			if r == ')' {
				tp.state = ""
			}
		default:
			tp.token.WriteRune(r)
		}
	}
	if tp.token.Len() > 0 {
		switch tp.state {
		case "\\", "\"", "'", "`":
		default:
			tp.appendThenResetToken()
		}
	}
	return tp.state != ""
}

func (tp *TokenParser) Reset() {
	tp.state = ""
	tp.Tokens = tp.Tokens[:0]
}

func (tp *TokenParser) State() string {
	return tp.state
}

func (tp *TokenParser) appendThenResetToken() {
	tp.Tokens = append(tp.Tokens, tp.token.String())
	tp.token.Reset()
}
