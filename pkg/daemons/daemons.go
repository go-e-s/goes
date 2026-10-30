// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package daemons

import (
	"context"
	"fmt"
	"os"

	"github.com/platinasystems/goes/v2/pkg/xos"
)

func DoAll(ctx context.Context, f func(*os.Process) error) error {
	procs, err := List(ctx)
	if err != nil {
		return err
	}
	for _, proc := range procs {
		cl, clerr := xos.CmdLine(ctx, proc)
		if t := f(proc); t != nil && err == nil {
			err = fmt.Errorf("%d: %w", proc.Pid, t)
			break
		} else if clerr == nil {
			fmt.Print(proc.Pid, "\t", cl, "\n")
		} else {
			fmt.Print(proc.Pid, "\t", clerr, "\n")
		}
	}
	return err
}
