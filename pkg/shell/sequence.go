// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
)

var SequenceEnding = []string{
	"}", ";;", ";&", "done", "else", "elif", "esac", "fi",
}

type Sequence struct {
	*Properties
	Statements []Statement
}

func IsSequenceEnding(s string, endings ...string) bool {
	if len(endings) == 0 {
		endings = SequenceEnding
	}
	for _, ending := range endings {
		if s == ending {
			return true
		}
	}
	return false
}

// Append statement input to first entry until it [IsSequenceEnding].
func NewSequence(
	ctx context.Context,
	input *Input,
	ps string,
	prop *Properties,
	first Statement,
	endings ...string,
) (*Sequence, error) {
	seq := &Sequence{Properties: prop}
	if first != nil {
		seq.Statements = append(seq.Statements, first)
	}
	for {
		stmt, err := input.Parse(ctx, ps)
		if err != nil {
			return seq, err
		}
		seq.Statements = append(seq.Statements, stmt)
		if IsSequenceEnding(stmt.String(), endings...) {
			break
		}
		if err = input.Heredocs(ctx, stmt); err != nil {
			return seq, err
		}
	}
	return seq, nil
}

func (seq *Sequence) Exec(ctx context.Context) error {
	if len(seq.Statements) == 0 {
		return nil
	}
	if seq.Statements[0].String() == "(" {
		// Clone parms simulate sub-shell where directory and
		// var changes do not effect parent.
		parms := xcontext.Value(ctx, &Global)
		ctx = xcontext.WithAlt(ctx, &Global, Parms{
			"?":      parms["?"],
			"0":      parms["0"],
			"#":      parms["#"],
			"@":      parms["@"],
			"OLDPWD": parms["OLDPWD"],
			"PWD":    parms["PWD"],
		})
	}
	for _, stmt := range seq.Statements {
		if err := stmt.Exec(ctx); err != nil && Flags.ExitOnError {
			return err
		}
	}
	return nil
}

func (seq *Sequence) Format(w fmt.State, verb rune) {
	var fPrint func(fmt.State, Statement)
	if w.Flag('#') {
		fPrint = func(w fmt.State, stmt Statement) {
			fmt.Fprintf(w, "%#v", stmt)
		}
	} else {
		fPrint = func(w fmt.State, stmt Statement) {
			fmt.Fprint(w, stmt)
		}
	}
	for i, stmt := range seq.Statements {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fPrint(w, stmt)
	}
}

func (seq *Sequence) Last() Statement {
	n := len(seq.Statements)
	if n == 0 {
		return nil
	}
	return seq.Statements[n-1]
}

func (seq *Sequence) Len() int {
	return len(seq.Statements)
}

func (*Sequence) String() string {
	return "sequence"
}

func (seq *Sequence) TrimLast() {
	n := len(seq.Statements)
	if n > 0 {
		seq.Statements = seq.Statements[:n-1]
	}
}
