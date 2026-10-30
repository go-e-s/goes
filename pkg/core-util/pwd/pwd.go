// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix

package pwd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"golang.org/x/sys/unix"
)

func Feature(ctx context.Context, args []string) error {
	var flags struct {
		Logical bool `flag:"L" usage:"Display the logical current working directory."`
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "PWD"
	err := flagset.Parse(args[1:], `
usage: PWD [-flags]
Print working directory.

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if flags.Logical {
		if wd := os.Getenv("PWD"); strings.HasPrefix(wd, "/") {
			if wdi, wde := os.Stat(wd); wde == nil {
				if doti, dote := os.Stat("."); dote == nil {
					if os.SameFile(wdi, doti) {
						fmt.Println(wd)
						return nil
					}
				}
			}
		}
	}
	wd, err := unix.Getwd()
	if err == nil {
		fmt.Println(wd)
	}
	return err
}
