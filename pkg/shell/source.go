// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xflag"
)

const SourceUsage xflag.UsageTextTemplate = `
usage: {{.Name}} FILE
Import file.

{{flags .}}`

type Source struct{ props *Properties }

func NewSource(props *Properties) Source {
	return Source{props}
}

func (src Source) Exec(ctx context.Context) error {
	ctx, args, _, err := src.props.expand(ctx)
	if err != nil {
		return err
	}

	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(xcontext.Value(ctx, &os.Stderr))

	if err = SourceUsage.Parse(flags, args[1:]); err != nil {
		return err
	} else {
		args = flags.Args()
	}

	if n := len(args); n == 0 {
		return xerrors.Incomplete("filename")
	} else if n > 1 {
		return xerrors.Invalid(args[1])
	}

	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()

	arg0 := filepath.Base(f.Name())
	args = args[1:]
	SetReadOnlyValue(Global, "0", arg0)
	SetReadOnlyValue(Global, "#", int64(len(args)))
	SetReadOnlyArray(Global, "@", args)
	return xerrors.Label(Shell(ctx, NewInputScript(arg0, f)), arg0)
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
