// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package ls

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"io/ioutil"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xtext"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

type PathInfo struct {
	path string
	fs.FileInfo
}

func (pi *PathInfo) String() string {
	return pi.Name()
}

type ls struct {
	One      bool   `flag:"1" usage:"List one entry per line."`
	MultiCol bool   `flag:"C" usage:"Force multi-column output."`
	All      bool   `flag:"a" usage:"Include dot entries."`
	Color    string `flag:"color" usage:"Color {auto, always, never}."`
	Long     bool   `flag:"l" usage:"Long format."`
	Reverse  bool   `flag:"r" usage:"Reverse sort order."`
	Tsort    bool   `flag:"t" usage:"Sort by descending time modified."`

	pgsz xtext.PageSize
}

func Feature(ctx context.Context, args []string) error {
	var fpis, dpis []*PathInfo

	ls := ls{
		Color: "auto",
	}

	lsStyle := ls.ls1
	lsSort := lsSortByName

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&ls)
	flagset.CompleteFlag = func(f *flag.Flag, arg string) []string {
		switch f.Name {
		case "color":
			return complete.Glossary([]string{
				"auto", "always", "never",
			}, arg)
		}
		return nil
	}
	flagset.Label = "LS"
	err := flagset.Parse(args[1:], `
usage: LS [-flags] [<file(s)>]
List directory contents.

`, flagset)
	if err != nil {
		return err
	}
	args = flagset.Args()

	isTerminal := term.IsTerminal(int(os.Stdout.Fd()))

	switch {
	case ls.One:
		lsStyle = ls.ls1
	case ls.Long:
		lsStyle = ls.lsl
	case ls.MultiCol:
		lsStyle = ls.lsC
	default:
		if isTerminal {
			lsStyle = ls.lsC
		} else {
			lsStyle = ls.ls1
		}
	}

	if ls.Color == "never" || !isTerminal {
		NoColor()
	}

	if ls.Tsort {
		if ls.Reverse {
			lsSort = lsReverseSortByTimeModified
		} else {
			lsSort = lsSortByTimeModified
		}
	} else if ls.Reverse {
		lsSort = lsReverseSortByName
	}

	ls.pgsz = xtext.GetPageSize(os.Stdout)

	if len(args) == 0 {
		doti, err := os.Stat(".")
		if err != nil {
			return err
		}
		dpis = append(dpis, &PathInfo{
			FileInfo: doti,
			path:     ".",
		})
	} else {
		for _, pat := range args {
			globs, err := filepath.Glob(pat)
			if err != nil {
				return err
			}
			if len(globs) == 0 {
				return fmt.Errorf("%s: %v", pat, unix.ENOENT)
			}
			for _, path := range globs {
				fi, err := os.Stat(path)
				if err != nil {
					return fmt.Errorf("%s: %v", path, err)
				}
				pi := &PathInfo{
					FileInfo: fi,
					path:     path,
				}
				if fi.IsDir() {
					dpis = append(dpis, pi)
				} else {
					fpis = append(fpis, pi)
				}
			}
		}
	}
	if len(fpis) > 0 {
		if !ls.All {
			fpis = lsNoDotFiles(fpis)
		}
		slices.SortFunc(fpis, lsSort)
		err = lsStyle(fpis)
		if len(dpis) > 0 {
			fmt.Println()
		}
	}
	shouldPrintDirName := len(dpis) > 1 || len(fpis) > 0
	for i, pi := range dpis {
		var fis []fs.FileInfo
		if shouldPrintDirName {
			if i > 0 {
				fmt.Println()
			}
			fmt.Print(pi.path)
			fmt.Print(":\n")
		}
		fpis = fpis[:0]
		if fis, err = ioutil.ReadDir(pi.path); err != nil {
			break
		}
		for _, fi := range fis {
			fpis = append(fpis, &PathInfo{
				FileInfo: fi,
				path:     filepath.Join(pi.path, fi.Name()),
			})
		}
		if !ls.All {
			fpis = lsNoDotFiles(fpis)
		}
		slices.SortFunc(fpis, lsSort)
		if err = lsStyle(fpis); err != nil {
			break
		}
	}
	return err
}

// List one file per line.
func (ls *ls) ls1(pis []*PathInfo) error {
	for _, pi := range pis {
		fmt.Print(pi.Color(), pi, Color[Restore])
		fmt.Println()
	}
	return nil
}

// Arrange file names in tabular form with names longer than 24 runes printed
// first on separate lines.
func (ls *ls) lsC(pis []*PathInfo) error {
	w, tbl := xtext.Tabulate(&ls.pgsz, pis)
	for _, line := range tbl {
		for _, pi := range line {
			if pi == nil {
				continue
			}
			fmt.Print(pi.Color())
			s := pi.Name()
			if uint(len(s)) < w {
				fmt.Printf("%-*s", w, s)
			} else {
				fmt.Print(s)
			}
			fmt.Print(Color[Restore])
		}
		fmt.Println()
	}
	return nil
}

// Long format.
func (ls *ls) lsl(pis []*PathInfo) error {
	var wUserName, wGroupName int
	var maxNHardLinks, maxSize uint
	var wMode int
	for _, pi := range pis {
		if n := len(pi.Mode().String()); n > wMode {
			wMode = n
		}
		if n := len(pi.UserName()); n > wUserName {
			wUserName = n
		}
		if n := len(pi.GroupName()); n > wGroupName {
			wGroupName = n
		}
		if n := pi.NHardLinks(); n > maxNHardLinks {
			maxNHardLinks = n
		}
		if n := uint(pi.Size()); n > maxSize {
			maxSize = n
		}
	}
	numberWidth := func(n uint) int {
		w := 1
		for i := uint(10); w < 19; w, i = w+1, i*10 {
			if n < i {
				break
			}
		}
		return w
	}
	wNHardLinks := numberWidth(maxNHardLinks)
	wSize := numberWidth(maxSize)
	aYearAgo := time.Now().AddDate(-1, 0, 0)
	for _, pi := range pis {
		var ts string
		mt := pi.ModTime()
		if mt.Before(aYearAgo) {
			ts = mt.Format("Jan 02  2006")
		} else {
			ts = mt.Format("Jan 02 15:04")
		}
		fmt.Printf("%*s ", wMode, pi.Mode())
		fmt.Printf("%*d ", wNHardLinks, pi.NHardLinks())
		fmt.Printf("%-*.*s ", wUserName, wUserName, pi.UserName())
		fmt.Printf("%-*.*s ", wGroupName, wGroupName, pi.GroupName())
		switch {
		case pi.IsBlockDevice() || pi.IsCharDevice():
			fmt.Printf("%4d, %4d ", pi.Major(), pi.Minor())
			fmt.Print(ts, " ")
			fmt.Print(pi.Color(), pi, Color[Restore])
		case pi.IsSymLink():
			fmt.Printf("%*d ", wSize, pi.Size())
			fmt.Print(ts, " ")
			fmt.Print(pi.Color(), pi, Color[Restore], " -> ")
			lnk, err := os.Readlink(pi.path)
			if err == nil {
				fmt.Print(lnk)
			} else {
				fmt.Println(err)
			}
		default:
			fmt.Printf("%*d ", wSize, pi.Size())
			fmt.Print(ts, " ")
			fmt.Print(pi.Color(), pi, Color[Restore])
		}
		fmt.Println()
	}
	return nil
}

func lsNoDotFiles(pis []*PathInfo) []*PathInfo {
	for i := 0; i < len(pis); {
		if strings.HasPrefix(pis[i].Name(), ".") {
			pis = slices.Delete(pis, i, i+1)
		} else {
			i += 1
		}
	}
	return pis
}

func lsReverseSortByName(a, b *PathInfo) int {
	al := strings.ToLower(a.Name())
	bl := strings.ToLower(b.Name())
	return cmp.Compare(bl, al)
}

func lsReverseSortByTimeModified(a, b *PathInfo) int {
	return cmp.Compare(a.ModTime().UnixNano(), b.ModTime().UnixNano())
}

func lsSortByName(a, b *PathInfo) int {
	al := strings.ToLower(a.Name())
	bl := strings.ToLower(b.Name())
	return cmp.Compare(al, bl)
}

func lsSortByTimeModified(a, b *PathInfo) int {
	return cmp.Compare(b.ModTime().UnixNano(), a.ModTime().UnixNano())
}
