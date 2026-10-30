// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Loop struct {
	props *Properties
	condition,
	body Statement
}

// <until> and <while>; <for> uses [NewForLoop]
func NewLoop(ctx context.Context, input *Input, props *Properties) (
	*Loop, error,
) {
	var err error
	name := props.String()
	loop := &Loop{props: props}
	if len(input.Tokens) == 0 {
		return loop, xerrors.Incomplete(name)
	}
	loop.condition, err = input.Parse(ctx, name+"-condition> ")
	if err != nil {
		return loop, err
	}
	err = input.Heredocs(ctx, loop.condition)
	if err == nil {
		err = loop.inputBody(ctx, input, name+"-body> ")
	}
	return loop, err
}

func (loop *Loop) inputBody(
	ctx context.Context, input *Input, ps string,
) error {
	var err error
	loop.body, err = input.Parse(ctx, ps)
	if err != nil {
		return err
	}
	if loop.body.String() == "do" {
		seq, err := NewSequence(ctx, input, "do> ", loop.props,
			loop.body, "done")
		if err != nil {
			return err
		}
		last := seq.Last()
		if last == nil {
			return xerrors.Incomplete("do")
		}
		if s := last.String(); s != "done" {
			return xerrors.Invalid(s)
		} else {
			loop.body = seq
		}
	}
	return err
}

func (loop *Loop) Exec(ctx context.Context) error {
	for {
		err := loop.condition.Exec(ctx)
		if err != nil {
			break
		}
		err = loop.body.Exec(ctx)
		if err != nil && Flags.ExitOnError {
			return err
		}
	}
	return nil
}

func (loop *Loop) Format(w fmt.State, verb rune) {
	loop.props.Format(w, verb)
	fmt.Fprintf(w, " %#v", loop.condition)
	if seq, ok := loop.body.(*Sequence); ok {
		fmt.Fprint(w, "\n", seq)
	} else {
		if _, ok = loop.condition.(*ForList); !ok {
			fmt.Fprint(w, ";")
		}
		fmt.Fprintf(w, " %#v", loop.body)
	}
}

func (loop *Loop) String() string {
	return loop.props.String()
}
