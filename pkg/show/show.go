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

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

// Overlay selection with embedded content.
type Overlay struct {
	Content fs.FS
	goes.Features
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

func (overlay Overlay) Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.CompleteParm = func(parms []string) []string {
		c := func(a []string) []string {
			return overlay.Features.Complete(ctx, a)
		}(parms)
		c = append(c, complete.FS(overlay.Content, parms)...)
		return c
	}
	flagset.Label = "OVERLAY"
	err := flagset.Parse(args[1:], `
usage: OVERLAY
Print object or result.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()
	n := len(args)
	if n == 0 {
		return xerrors.Incomplete("object")
	}

	file, err := overlay.Content.Open(args[0])
	if err == nil {
		err = showContent(ctx, overlay.Content, file, args)
	} else if feature, ok := overlay.Features[args[0]]; ok {
		err = feature(ctx, args)
	} else {
		return xerrors.NotFound(args[0])
	}
	if err != nil &&
		!xerrors.IsUsage(err) &&
		!xerrors.IsCompletions(err) &&
		!xerrors.IsMarked(err) {
		err = xerrors.Label(err, args[0])
	}
	return err
}

func showContent(
	ctx context.Context, content fs.FS, f fs.File, args []string,
) error {
	var (
		b     []byte
		subfs fs.FS
		subf  fs.File
	)
	defer f.Close()
	flagset := goes.NewFlagSet(args[0])
	flagset.CompleteParm = func(parms []string) []string {
		sub, err := fs.Sub(content, flagset.Name())
		if err == nil {
			return complete.FS(sub, parms)
		}
		return nil
	}
	flagset.Label = "CONTENT"
	err := flagset.Parse(args[1:], `
usage: CONTENT
Print embedded directory or file.`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		if fi.IsDir() {
			err = xerrors.ErrIncomplete
		} else if b, err = io.ReadAll(f); err == nil {
			_, err = os.Stdout.Write(b)
		}
	} else if subfs, err = fs.Sub(content, fi.Name()); err != nil {
	} else if subf, err = subfs.Open(args[0]); err == nil {
		err = showContent(ctx, subfs, subf, args)
	}
	return err
}
