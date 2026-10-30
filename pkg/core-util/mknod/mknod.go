// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// go:build unix

package mknod

import (
	"context"
	"flag"
	"os"
	"strconv"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"golang.org/x/sys/unix"
)

func Feature(ctx context.Context, args []string) error {
	var m os.FileMode
	var filetype uint32
	flags := struct {
		Mode func(string) error `flag:"m" usage:"Octal permission bits. (default 0)"`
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
	flagset.CompleteParm = func(parms []string) []string {
		if len(parms) == 2 {
			kinds := []string{"b", "c", "u", "d", "p"}
			return complete.Glossary(kinds, parms[1])
		}
		return nil
	}
	flagset.Label = "MKNOD"
	err := flagset.Parse(args[1:], `
usage: MKNOD [-flags] <name> <type> [<major> <minor>]
Make block, character, or pipe device files.",

`, flagset, `
Types
  b	Block
  c, u	Character (unbuffered)
  d	Directory
  p	FIFO
`)
	if err != nil {
		return err
	}

	args = flag.Args()
	switch len(args) {
	case 0:
		return xerrors.Incomplete("name")
	case 1:
		return xerrors.Incomplete("type")
	}
	switch args[1] {
	case "b":
		filetype = unix.S_IFBLK
	case "c", "u":
		filetype = unix.S_IFCHR
	case "p":
		filetype = unix.S_IFIFO
	case "d":
		filetype = unix.S_IFDIR
	case "r":
		filetype = unix.S_IFREG
	default:
		return xerrors.Invalid(args[1])
	}
	filetype |= uint32(m)
	var maj, min uint64
	if len(args) > 2 {
		if maj, err = strconv.ParseUint(args[2], 10, 8); err != nil {
			return xerrors.Label(err, "major")
		}
	}
	if len(args) > 3 {
		if min, err = strconv.ParseUint(args[3], 10, 8); err != nil {
			return xerrors.Label(err, "minor")
		}
	}
	return unix.Mknod(args[0], filetype, int((maj*256)+min))
}
