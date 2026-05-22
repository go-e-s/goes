// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"os"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
)

type And struct{ Left, Right Statement }

func NewAnd(ctx context.Context, input *Input, left Statement) (*And, error) {
	right, err := input.Parse(ctx, "and> ")
	return &And{left, right}, err
}

func (and *And) Exec(ctx context.Context) error {
	err := and.Left.Exec(ctx)
	if err == nil {
		err = and.Right.Exec(ctx)
	}
	return err
}

func (and *And) Format(w fmt.State, verb rune) {
	fmt.Fprintln(w, and.Left, "&&")
	fmt.Fprint(w, and.Right)
}

func (and And) ScanHeredocs(ctx context.Context, input *Input) error {
	err := input.Heredocs(ctx, and.Left)
	if err == nil {
		err = input.Heredocs(ctx, and.Right)
	}
	return err
}

func (*And) String() string {
	return "and"
}

type Pipe struct{ Left, Right Statement }

func NewPipe(ctx context.Context, input *Input, left Statement) (*Pipe, error) {
	right, err := input.Parse(ctx, "or> ")
	return &Pipe{left, right}, err
}

func (pipe *Pipe) Exec(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	WG.Go(func() {
		defer pw.Close()
		err := pipe.Left.Exec(xcontext.WithAlt(ctx, &os.Stdout, pw))
		if err != nil {
			ew := xcontext.Value(ctx, &os.Stderr)
			fmt.Fprintln(ew, err)
		}
	})
	for right := pipe.Right; err == nil; {
		if nextpipe, isPipe := right.(*Pipe); isPipe {
			pr, err = nextpipe.nextrun(ctx, pr)
			right = nextpipe.Right
		} else {
			err = right.Exec(xcontext.WithAlt(ctx, &os.Stdin, pr))
			break
		}
	}
	return err
}

func (pipe *Pipe) nextrun(ctx context.Context, r *os.File) (*os.File, error) {
	pr, pw, err := os.Pipe()
	if err == nil {
		WG.Go(func() {
			defer pw.Close()
			ctx = xcontext.WithAlt(ctx, &os.Stdin, r)
			ctx = xcontext.WithAlt(ctx, &os.Stdout, pw)
			err := pipe.Left.Exec(ctx)
			if err != nil {
				ew := xcontext.Value(ctx, &os.Stderr)
				fmt.Fprintln(ew, err)
			}
		})
	}
	return pr, err
}

func (pipe *Pipe) Format(w fmt.State, verb rune) {
	fmt.Fprintln(w, pipe.Left, "|")
	fmt.Fprint(w, pipe.Right)
}

func (pipe *Pipe) ScanHeredocs(ctx context.Context, input *Input) error {
	// Don't rescan heredocs is left side is pipe
	if _, ok := pipe.Left.(*Pipe); !ok {
		if err := input.Heredocs(ctx, pipe.Left); err != nil {
			return err
		}
	}
	return nil
}

func (*Pipe) String() string {
	return "pipe"
}

type Or struct{ Left, Right Statement }

func NewOr(ctx context.Context, input *Input, left Statement) (*Or, error) {
	right, err := input.Parse(ctx, "or> ")
	return &Or{left, right}, err
}

func (or *Or) Exec(ctx context.Context) error {
	err := or.Left.Exec(ctx)
	if err != nil {
		err = or.Right.Exec(ctx)
	}
	return err
}

func (or *Or) Format(w fmt.State, verb rune) {
	fmt.Fprintln(w, or.Left, "||")
	fmt.Fprint(w, or.Right)
}

func (or *Or) ScanHeredocs(ctx context.Context, input *Input) error {
	err := input.Heredocs(ctx, or.Left)
	if err == nil {
		err = input.Heredocs(ctx, or.Right)
	}
	return err
}

func (*Or) String() string {
	return "or"
}
