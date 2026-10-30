// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package log

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xos"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "LOG"
	err := flagset.Parse(args[1:], `
usage: LOG [- | message...]
Log message, or stdin with '-' or no args.`)
	if err != nil {
		return err
	}

	var wc io.WriteCloser
	switch args[0] {
	case "debug":
		wc, err = xos.OpenDebugLog()
	case "errata":
		wc, err = xos.OpenErrorLog()
	case "fault":
		wc, err = xos.OpenFaultLog()
	case "info":
		wc, err = xos.OpenInfoLog()
	case "notice":
		fallthrough
	default:
		wc, err = xos.OpenNoticeLog()
	}
	if err != nil {
		return err
	}
	defer wc.Close()

	if args = flagset.Args(); len(args) == 0 || args[0] == "-" {
		_, err = io.Copy(wc, os.Stdin)
	} else {
		fmt.Fprintln(wc, strings.Join(args, " "))
	}

	return err
}
