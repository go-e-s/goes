// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package mkdir

import (
	"context"
	"flag"
	"os"
	"strconv"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

func Feature(ctx context.Context, args []string) error {
	var m os.FileMode = 0777
	flags := struct {
		All bool `flag:"p" usage:"Make parents as needed."`

		Mode func(string) error `flag:"m" usage:"Octal permission bits. (default 0777)"`
	}{
		Mode: func(s string) error {
			u, err := strconv.ParseUint(s, 8, 32)
			if err != nil {
				return xerrors.Label(err, "m")
			}
			m = os.FileMode(u)
			return nil
		},
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "MKDIR"
	err := flagset.Parse(args[1:], `
usage: MKDIR [-flags] <directory>...
Create directory.

`, flagset)
	if err != nil {
		return err
	}
	args = flag.Args()

	mkdir := os.Mkdir
	if flags.All {
		mkdir = os.MkdirAll
	}

	for _, dn := range args {
		if err = mkdir(dn, m); err != nil {
			break
		}
		goes.Verbose.Println("mkdir: created directory:", dn)
	}
	return err
}
