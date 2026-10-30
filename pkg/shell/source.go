// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Source struct{ props *Properties }

func NewSource(props *Properties) Source {
	return Source{props}
}

func (src Source) Exec(ctx context.Context) error {
	ctx, args, _, err := src.props.expand(ctx)
	if err != nil {
		return err
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "SOURCE"
	err = flagset.Parse(args[1:], `
usage: SOURCE FILE
Import file.`)
	if err != nil {
		return err
	}

	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Incomplete("filename")
	}

	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()

	bn := filepath.Base(f.Name())
	args = args[1:]
	SetReadOnlyValue(Global, "0", bn)
	SetReadOnlyValue(Global, "#", int64(len(args)))
	SetReadOnlyArray(Global, "@", args)
	return xerrors.Label(Shell(ctx, NewInputScript(bn, f)), bn)
}

func (src Source) Format(w fmt.State, verb rune) {
	for i, arg := range src.props.Args {
		if i > 0 {
			fmt.Fprint(w, " ")
		}
		fmt.Fprint(w, arg)
	}
}

func (src Source) String() string {
	return src.props.String()
}
