// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package cat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/platinasystems/goes/v2/pkg/goes"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	err := flagset.Parse(args[1:], `
usage: cat [- | file]...
Concatenate file(s) or stdin (-) to stdout.`)
	if err != nil {
		return err
	}

	if args = flagset.Args(); len(args) == 0 {
		args = append(args, "-")
	}

	for _, fn := range args {
		var f *os.File
		var fi os.FileInfo
		if err = ctx.Err(); err != nil {
		} else if fn == "-" {
			_, err = io.Copy(os.Stdout, os.Stdin)
		} else if f, err = os.Open(fn); err != nil {
			err = fmt.Errorf("%s: %w", fn, errors.Unwrap(err))
		} else if fi, err = f.Stat(); err != nil {
		} else if fi.IsDir() {
			err = fmt.Errorf("%s: is a directory", fn)
		} else {
			_, err = io.Copy(os.Stdout, f)
			f.Close()
		}
		if err != nil {
			break
		}
	}
	return err
}
