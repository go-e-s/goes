// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package rm

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type rm struct {
	Dirs    bool `flag:"d" usage:"Remove empty directories."`
	Force   bool `flag:"f" usage:"Ignore nonexistent files and arguments, never prompt."`
	Recurse bool `flag:"r" usage:"Remove directories and their contents recursively."`
}

func Feature(ctx context.Context, args []string) error {
	var rm rm
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&rm)
	flagset.Label = "RM"
	err := flagset.Parse(args[1:], `
usage: RM [-flags] <name>...
Remove named files.  By default, it does not remove directories.

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()
	if len(args) == 0 {
		return xerrors.Incomplete("name")
	}

	for _, name := range args {
		var fi os.FileInfo
		if fi, err = os.Stat(name); err != nil {
			if os.IsNotExist(err) {
				if rm.Force {
					continue
				}
			}
			if err != nil {
				break
			}
		}
		if fi.IsDir() {
			if err = rm.dir(name); err != nil {
				break
			}
		} else if err = os.Remove(name); err != nil {
			break
		} else {
			goes.Verbose.Println("Removed", name)
		}
	}
	return err
}

func (rm *rm) dir(name string) error {
	fis, err := ioutil.ReadDir(name)
	if err != nil {
		return err
	}
	if len(fis) > 0 {
		if !rm.Recurse {
			return fmt.Errorf("%s: isn't empty", name)
		}
		for _, fi := range fis {
			pn := filepath.Join(name, fi.Name())
			if fi.IsDir() {
				rm.dir(pn)
			} else if err = os.Remove(pn); err != nil {
				return err
			} else {
				goes.Verbose.Println("Removed", pn)
			}
		}
	}
	if !rm.Dirs && !rm.Recurse {
		return fmt.Errorf("%s: is a directory", name)
	}
	if err = os.Remove(name); err != nil {
		return err
	}
	goes.Verbose.Println("Removed", name)
	return nil
}
