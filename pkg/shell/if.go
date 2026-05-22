// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
)

type If struct {
	*Properties
	Condition, Then, Else Statement
}

func NewIf(ctx context.Context, input *Input, prop *Properties) (
	Statement, error,
) {
	var err error
	stmt := &If{Properties: prop}
	ps := prop.String() + "> "
	if stmt.Condition, err = input.Parse(ctx, ps); err != nil {
		return stmt, err
	}
	if err = input.Heredocs(ctx, stmt.Condition); err != nil {
		return stmt, err
	}
	if stmt.Then, err = input.Parse(ctx, ps); err != nil {
		return stmt, err
	}
	if stmt.Then.String() != "then" {
		return stmt, err
	}
	seq, err := NewSequence(ctx, input, "then> ", prop, stmt.Then,
		"elif", "else", "fi")
	if err != nil {
		return stmt, err
	}
	last := seq.Last()
	if last == nil {
		return stmt, prop.Incomplete("then")
	}
	switch s := last.String(); s {
	case "elif":
		seq.TrimLast()
		stmt.Then = seq
		elif := last.(NoOp).props
		stmt.Else, err = NewIf(ctx, input, elif)
	case "else":
		seq.TrimLast()
		stmt.Then = seq
		els := last
		stmt.Else, err = NewSequence(ctx, input, "else> ", prop,
			els, "fi")
	case "fi":
		stmt.Then = seq
	default:
		err = prop.Invalid(s)
	}
	return stmt, err
}

func (p *If) Exec(ctx context.Context) error {
	err := p.Condition.Exec(ctx)
	if err == nil {
		err = p.Then.Exec(ctx)
	} else {
		err = p.Else.Exec(ctx)
	}
	return err
}

func (p *If) Format(w fmt.State, verb rune) {
	fmt.Fprintf(w, "%v %#v", p.Properties, p.Condition)
	fmt.Fprint(w, "\n", p.Then)
	if p.Else != nil {
		fmt.Fprint(w, "\n", p.Else)
	}
}
