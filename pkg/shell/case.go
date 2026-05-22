// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Case struct {
	props   *Properties
	Clauses []*CaseClause
	esac    string
}

func NewCase(ctx context.Context, input *Input, props *Properties) (
	Statement, error,
) {
	c := &Case{props: props}
	for arg, ok := input.Pull(); ok; arg, ok = input.Pull() {
		props.Args = append(props.Args, arg)
		if arg == "in" {
			break
		}
	}
	for {
		cc, err := NextCaseClause(ctx, input)
		if err != nil || cc == nil {
			c.esac = input.String()
			return c, err
		}
		c.Clauses = append(c.Clauses, cc)
		last := cc.Sequence.Last()
		if last == nil || last.String() == "esac" {
			break
		}
	}
	return c, nil
}

func (c *Case) Exec(ctx context.Context) error {
	if n := len(c.props.Args); n < 3 {
		return xerrors.Incomplete("case")
	} else if n != 3 {
		return xerrors.Invalid(c.props.Args[3:])
	}
	word := c.props.Args[1]
	for _, cc := range c.Clauses {
		for _, pat := range cc.Patterns {
			match, err := filepath.Match(pat, word)
			if err != nil {
				return xerrors.Label(err, pat)
			}
			if match {
				return cc.Exec(ctx)
			}
		}
	}
	return nil
}

func (c *Case) Format(w fmt.State, verb rune) {
	c.props.Format(w, verb)
	for _, cc := range c.Clauses {
		fmt.Fprint(w, "\n", cc)
	}
	if len(c.esac) > 0 {
		fmt.Fprint(w, "\n", c.esac, " esac")
	}
}

func (c *Case) String() string {
	return c.props.String()
}

type CaseClause struct {
	trace    string
	Patterns []string
	*Sequence
}

func NextCaseClause(ctx context.Context, input *Input) (*CaseClause, error) {
	var (
		err  error
		more bool
		pat  string
		s    string
	)
	for {
		s, err = input.Prompt(ctx, "case> ")
		if err != nil {
			return nil, err
		}
		if s = strings.TrimSpace(s); len(s) > 0 {
			break
		}
	}
	if s == "esac" {
		return nil, nil
	}
	cc := new(CaseClause)
	cc.trace = input.String()
	for {
		pat, s, more, err = NextCasePattern(s)
		if err != nil {
			return cc, err
		}
		cc.Patterns = append(cc.Patterns, pat)
		if !more {
			break
		}
	}
	if s = strings.TrimSpace(s); len(s) > 0 {
		var tp TokenParser
		for more = tp.Parse(s); more; more = tp.Parse(s) {
			if s, err = input.Prompt(ctx, "case> "); err != nil {
				return cc, err
			}
		}
		input.Tokens = tp.Tokens
	}
	cc.Sequence, err =
		NewSequence(ctx, input, "case> ", nil, nil, ";;", "esac")
	return cc, err
}

func (cc *CaseClause) Format(w fmt.State, ver rune) {
	fmt.Fprint(w, cc.trace, " ")
	for i, pattern := range cc.Patterns {
		if i > 0 {
			fmt.Fprint(w, " | ")
		}
		fmt.Fprint(w, pattern)
	}
	fmt.Fprint(w, ")")
	if cc.Sequence.Len() > 0 {
		fmt.Fprint(w, "\n", cc.Sequence)
	}
}

var (
	ErrInvalidPattern    = xerrors.Label(xerrors.ErrInvalid, "pattern")
	ErrIncompletePattern = xerrors.Label(xerrors.ErrIncomplete, "pattern")
)

func NextCasePattern(s string) (pattern, rem string, more bool, err error) {
	var state string
	s = strings.TrimSpace(s)
	for i, r := range s {
		switch state {
		case "":
			switch r {
			case '|':
				pattern = strings.Clone(s[:i])
				rem = s[i+1:]
				more = true
				return
			case ')':
				pattern = strings.Clone(s[:i])
				rem = s[i+1:]
				more = false
				return
			case ' ', '\t':
				pattern = strings.Clone(s[:i])
				state = " "
			case '[':
			}
		case " ":
			switch r {
			case '|':
				rem = s[i+1:]
				more = true
				return
			case ')':
				rem = s[i+1:]
				more = false
				return
			case ' ', '\t':
			default:
				err = ErrInvalidPattern
				return
			}
		case "[":
			switch r {
			case ']':
				state = ""
			case '\\':
				state = "[\\"
			}
		case "[\\":
			state = "["
		}
	}
	err = ErrIncompletePattern
	return
}
