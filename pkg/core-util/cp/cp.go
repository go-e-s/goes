// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package cp

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type cp struct {
	IsFile bool   `flag:"T" usage:"Treat destination as a normal file."`
	Dir    string `flag:"t" usage:"Copy all sources to directory."`
}

func Feature(ctx context.Context, args []string) error {
	var cp cp

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&cp)
	flagset.Label = "CP"
	err := flagset.Parse(args[1:], `
usage: CP [-v] [-T] <source> <destination>
       CP [-v] <source>... <directory>
       CP [-v] -t <directory> <source>...
Copy source to destination, or multiple source(s) to a directory.

`, flagset)
	if err != nil {
		return err
	}
	args = flagset.Args()

	if cp.IsFile {
		switch len(args) {
		case 0:
			err = xerrors.Incomplete("source")
		case 1:
			err = xerrors.Incomplete("destination")
		case 2:
			err = cp.cp(args[0], args[1])
		default:
			err = xerrors.Invalid(args[2:])
		}
	} else if len(cp.Dir) > 0 {
		if len(args) == 0 {
			err = xerrors.Incomplete("source")
		} else if err = chkdir(cp.Dir); err == nil {
			for _, source := range args {
				base := filepath.Base(source)
				dest := filepath.Join(cp.Dir, base)
				err = cp.cp(source, dest)
				if err != nil {
					break
				}
			}
		}
	} else {
		switch len(args) {
		case 0:
			err = xerrors.Incomplete("source")
		case 1:
			var wd string
			if wd, err = os.Getwd(); err == nil {
				base := filepath.Base(args[0])
				dest := filepath.Join(wd, base)
				err = cp.cp(args[0], dest)
			}
		case 2:
			err = cp.cp(args[0], args[1])
		default:
			dir := args[len(args)-1]
			if err = chkdir(dir); err == nil {
				for _, t := range args[:len(args)-1] {
					b := filepath.Base(t)
					l := filepath.Join(dir, b)
					err = cp.cp(t, l)
					if err != nil {
						break
					}
				}
			}
		}
	}
	return err
}

func (cp *cp) cp(source, dest string) error {
	var w io.WriteCloser
	var i fs.FileInfo
	r, err := os.Open(source)
	if err != nil {
		return err
	}
	defer r.Close()
	if i, err = os.Stat(dest); err == nil {
		w, err = os.OpenFile(dest, os.O_WRONLY|os.O_TRUNC, i.Mode())
	} else if !errors.Is(err, fs.ErrNotExist) {
	} else if i, err = r.Stat(); err == nil {
		w, err = os.OpenFile(dest, os.O_WRONLY|os.O_CREATE, i.Mode())
	}
	if err == nil {
		defer w.Close()
		if _, err = io.Copy(w, r); err == nil {
			goes.Verbose.Println("Copied", source, "to", dest)
		}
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
