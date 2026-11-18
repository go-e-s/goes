// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package show

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type FS struct {
	fs.FS
}

func (v FS) Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "FILE"
	err := flagset.Parse(args[1:], `
usage: FILE
Print content.`)
	if err != nil {
		return err
	}

	f, err := v.FS.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return xerrors.Invalid(args[0])
	}
	b, err := io.ReadAll(f)
	if err == nil {
		_, err = os.Stdout.Write(b)
	}
	return err
}

type Reference[T any] struct {
	P *T
}

func (r Reference[T]) Feature(ctx context.Context, args []string) error {
	return show(args, func() (string, error) {
		return fmt.Sprint(*r.P), nil
	})
}

type Value[T any] struct {
	V T
}

func (v Value[T]) Feature(ctx context.Context, args []string) error {
	return show(args, func() (string, error) {
		return fmt.Sprint(v.V), nil
	})
}

type Result[T any] struct {
	F func() T
}

func (r Result[T]) Feature(ctx context.Context, args []string) error {
	return show(args, func() (string, error) {
		return fmt.Sprint(r.F()), nil
	})
}

type QualifiedResult[T any] struct {
	F func() (T, error)
}

func (q QualifiedResult[T]) Feature(ctx context.Context, args []string) error {
	return show(args, func() (string, error) {
		var s string
		r, err := q.F()
		if err == nil {
			s = fmt.Sprint(r)
		}
		return s, err
	})
}

func show(args []string, f func() (string, error)) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "RESULT"
	err := flagset.Parse(args[1:], `
usage: RESULT
Print object or result.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	s, err := f()
	if err != nil {
		return err
	}
	if len(s) > 0 {
		fmt.Print(s)
	}
	return nil
}
