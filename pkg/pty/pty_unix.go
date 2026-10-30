// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package pty

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xexec"
	"github.com/platinasystems/goes/v2/pkg/xsync"
	"golang.org/x/sys/unix"
)

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		R uint `flag:"r" usage: "Rows."`
		C uint `flag:"c" usage: "Columns."`
		X uint `flag:"x" usage: "X-pixels."`
		Y uint `flag:"y" usage: "Y-pixels."`
	}{
		R: 24,
		C: 80,
		X: 0,
		Y: 0,
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "PTY"
	err := flagset.Parse(args[1:], `
usage: PTY [flags] <feature> [args]
Execute feature in an allocated TTY.

`, flagset)
	if err != nil {
		return err
	}
	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Incomplete("feature")
	}

	var wg xsync.WaitGroup
	defer wg.Wait()

	ws := pty.Winsize{
		Rows: uint16(flags.R),
		Cols: uint16(flags.C),
		X:    uint16(flags.X),
		Y:    uint16(flags.Y),
	}
	ptmx, tty, err := pty.Open()
	if err != nil {
		return err
	}
	if err = pty.Setsize(tty, &ws); err != nil {
		ptmx.Close()
		return fmt.Errorf("resize: %w", err)
	}

	stdin := xcontext.Stdin(ctx)
	stdout := xcontext.Stdout(ctx)

	wg.Go(func() {
		io.Copy(ptmx, stdin)
		ptmx.Close()
		io.ReadAll(stdin)
	})

	wg.Go(func() {
		io.Copy(stdout, xcontext.WithNBR(ctx, ptmx))
	})

	cmd := exec.CommandContext(ctx, program.Path(), args...)
	cmd.Args[0] = program.MainPackageName()
	cmd.Stdin = tty
	cmd.Stdout = tty
	cmd.Stderr = tty
	cmd.SysProcAttr = &unix.SysProcAttr{
		Setsid:  true,
		Setctty: true,
	}
	if err = cmd.Start(); err == nil {
		if os.Geteuid() == 0 {
			hostname, _ := os.Hostname()
			utx := xexec.NewUserProcess("root", tty.Name(),
				hostname, cmd.Process.Pid)
			defer utx.Died()
		}
		err = cmd.Wait()
	}
	return err
}
