// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package env

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xexec"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.CompleteParm = func(parms []string) []string {
		if len(parms) == 2 {
			return xexec.Match(parms[1])
		}
		return nil
	}
	flagset.Label = "ENV"
	err := flagset.Parse(args[1:], `
usage: ENV [<var>=<val>]... [<external> <args>]
Set environment and execute external command, or print environment.
`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()
	environ := os.Environ()

	for len(args) > 0 {
		eq := strings.Index(args[0], "=")
		if eq < 0 {
			break
		}
		for i, env := range environ {
			if strings.HasPrefix(env, args[0][:eq+1]) {
				environ[i] = args[0]
				eq = -1
				break
			}
		}
		if eq > 0 {
			environ = append(environ, args[0])
		}
		args = args[1:]
	}

	if len(args) == 0 {
		for _, env := range environ {
			fmt.Println(env)
		}
		return nil
	}

	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = environ
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
