// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package system

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xexec"
	"golang.org/x/term"
)

func Feature(ctx context.Context, args []string) error {
	var flags struct {
		Restrict    bool `flag:"p" usage:"Restricted path search."`
		VeryVerbose bool `flag:"V" usage:"More verbose report."`
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)

	flagset.CompleteParm = func(parms []string) []string {
		if len(parms) == 1 {
			return xerrors.Completions(xexec.Match(parms[0]))
		}
		return nil
	}

	flagset.Label = "SYSTEM"
	err := flagset.Parse(args[1:], `
usage: SYSTEM [-flags] <external> [args]
Execute external command.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Incomplete("external")
	}

	lookpath := exec.LookPath
	if flags.Restrict {
		lookpath = xexec.RestrictedLookPath
	}
	fp, err := lookpath(args[0])
	if err != nil {
		return err
	}
	if flags.VeryVerbose {
		fmt.Println(args[0], "is", fp)
		return nil
	}
	if goes.Verbose.IsEnabled() {
		goes.Verbose.Println(fp)
		return nil
	}
	cmd := exec.CommandContext(ctx, fp, args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if f, ok := cmd.Stdout.(*os.File); ok {
		if fd := int(f.Fd()); term.IsTerminal(fd) {
			cmd.SysProcAttr, err = xexec.InteractiveSysProcAttr()
		}
	}
	if err = cmd.Start(); err == nil {
		err = cmd.Wait()
	}
	return err
}
