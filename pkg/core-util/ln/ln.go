// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package ln

import (
	"context"
	"flag"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type ln struct {
	Suffix string `flag:"S" usage:"Backup file suffix."`
	Normal bool   `flag:"T" usage:"Name argument is a normal file."`
	Backup bool   `flag:"b" usage:"Backup target (if exists) before making link."`
	Force  bool   `flag:"f" usage:"Remove existing destinations."`
	Sym    bool   `flag:"s" usage:"Make symlinks instead of hardlinks."`
	Dir    string `flag:"t" usage:"Specify directory in which to create the links."`
}

func Feature(ctx context.Context, args []string) error {
	ln := ln{
		Suffix: "~",
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&ln)
	flagset.CompleteFlag = func(f *flag.Flag, arg string) []string {
		switch f.Name {
		case "t":
			return complete.Dir(arg)
		}
		return nil
	}
	err := flagset.Parse(args[1:], `
usage: ln [-flags] -t <directory> <target>...
       ln [-flags] -T <target> <name>
       ln [-flags] <target> <link>
       ln [-flags] <target>... <directory>
       ln [-flags] <target-path>
Create a link to the specified target(s).

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if ln.Normal {
		switch len(args) {
		case 0:
			err = xerrors.Incomplete("target")
		case 1:
			err = xerrors.Incomplete("name")
		case 2:
			err = ln.ln(args[0], args[1])
		default:
			err = xerrors.Invalid(args[2:])
		}
	} else if len(ln.Dir) > 0 {
		switch len(args) {
		case 0:
			err = xerrors.Incomplete("directory")
		case 1:
			err = xerrors.Incomplete("target(s)")
		default:
			if err = chkdir(ln.Dir); err == nil {
				for _, t := range args {
					base := filepath.Base(t)
					l := filepath.Join(ln.Dir, base)
					err = ln.ln(t, l)
					if err != nil {
						break
					}
				}
			}
		}
	} else {
		switch len(args) {
		case 0:
			err = xerrors.Incomplete("target")
		case 1:
			if filepath.Dir(args[0]) == "." {
				err = xerrors.Incomplete("link")
			} else {
				var wd string
				if wd, err = os.Getwd(); err == nil {
					base := filepath.Base(args[0])
					l := filepath.Join(wd, base)
					err = ln.ln(args[0], l)
				}
			}
		case 2:
			err = ln.ln(args[0], args[1])
		default:
			dir := args[len(args)-1]
			if err = chkdir(dir); err == nil {
				for _, t := range args[:len(args)-1] {
					base := filepath.Base(t)
					l := filepath.Join(dir, base)
					err = ln.ln(t, l)
					if err != nil {
						break
					}
				}
			}
		}
	}
	return err
}

func (ln *ln) ln(target, link string) error {
	var err error
	if _, err = os.Stat(link); err == nil {
		if !ln.Force {
			return xerrors.Label(fs.ErrExist, link)
		}
		if ln.Backup {
			bu := link + ln.Suffix
			if err = os.Link(link, bu); err != nil {
				return err
			}
		}
		if err = (os.Remove(link)); err != nil {
			return err
		}
		goes.Verbose.Println("Removed", link)
	} else if !os.IsNotExist(err) {
		return err
	}
	linked := "Linked"
	if ln.Sym {
		linked = "Symlinked"
		err = os.Symlink(target, link)
	} else {
		err = os.Link(target, link)
	}
	if err == nil {
		goes.Verbose.Println(linked, target, "to", link)
	}
	return err
}

func chkdir(name string) error {
	fi, err := os.Stat(name)
	if err == nil {
		if !fi.IsDir() {
			err = xerrors.Invalid(name)
		}
	}
	return err
}
