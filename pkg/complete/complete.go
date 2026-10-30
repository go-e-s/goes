// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2024 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package complete

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func dorf(arg string, dironly bool) (c []string) {
	dn := filepath.Dir(arg)
	bn := filepath.Base(arg)
	if bn == "." || bn == "/" {
		bn = ""
	}
	rdn := dn
	if len(rdn) == 0 {
		rdn = "."
	} else if strings.HasPrefix(dn, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		rdn = strings.Replace(dn, "~", home, 1)
	}
	dir, err := os.ReadDir(rdn)
	if err != nil {
		return
	}
	for _, de := range dir {
		if s := de.Name(); len(bn) == 0 || strings.HasPrefix(s, bn) {
			fn := filepath.Join(dn, s)
			if fi, err := os.Stat(fn); err == nil {
				if dironly && !fi.IsDir() {
					continue
				}
			}
			c = append(c, fn)
		}
	}
	return
}

func Dir(arg string) []string {
	return dorf(arg, true)
}

func File(arg string) []string {
	return dorf(arg, false)
}

func FS(content fs.FS, args []string) (c []string) {
	if len(args) == 0 {
		if des, err := fs.ReadDir(content, "."); err == nil {
			c = make([]string, len(des))
			for i, de := range des {
				c[i] = de.Name()
			}
		}
	} else {
		fn := path.Join(args...)
		if f, err := content.Open(fn); err == nil {
			f.Close()
			c = []string{fn}
		} else {
			dn := "."
			if len(args) > 1 {
				dn = path.Join(args[:len(args)-1]...)
			}
			prefix := args[len(args)-1]
			if des, err := fs.ReadDir(content, dn); err == nil {
				for _, de := range des {
					s := de.Name()
					if strings.HasPrefix(s, prefix) {
						c = append(c, s)
					}
				}
			}
		}
	}
	return
}

func Glob(pattern string, altdirs ...string) []string {
	if strings.HasPrefix(pattern, "-") {
		return nil
	}
	slashed := filepath.ToSlash(pattern)
	if strings.HasPrefix(slashed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		pattern = strings.Replace(pattern, "~", home, 1)
		cs, err := filepath.Glob(pattern)
		if err != nil {
			return nil
		}
		for i, c := range cs {
			cs[i] = strings.Replace(c, home, "~", 1)
		}
		return cs
	}
	cs, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	if filepath.IsAbs(pattern) ||
		strings.HasPrefix(slashed, "./") ||
		strings.HasPrefix(slashed, "../") {
		return cs
	}
	for _, altdir := range altdirs {
		altpat := filepath.Join(altdir, pattern)
		if more, err := filepath.Glob(altpat); err == nil {
			for i, s := range more {
				more[i], _ = filepath.Rel(altdir, s)
			}
			cs = append(cs, more...)
		}
	}
	return cs
}

func Glossary(l []string, arg string) (c []string) {
	for _, s := range l {
		if len(arg) == 0 || strings.HasPrefix(s, arg) {
			c = append(c, s)
		}
	}
	return
}
