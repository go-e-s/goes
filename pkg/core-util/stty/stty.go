// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix

package stty

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"golang.org/x/term"
)

type namedVchar struct {
	name  string
	vchar uint
}

type namedFlag struct {
	name string
	flag uint64
}

var tty = os.Stdin

func Feature(ctx context.Context, args []string) error {
	var flags struct {
		All bool   `flag:"a" usage:"Display all settings."`
		TTY string `flag:"f" usage:"Usage named TTY instead of stdin."`
		G   bool   `flag:"g" usage:"Display restore settings."`
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "STTY"
	err := flagset.Parse(args[1:], `
usage: STTY [-flags] [setting(s)]
Change and print terminal line settings.
`, flagset, Settings)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if len(flags.TTY) > 0 {
		var err error
		tty, err = os.Open(flags.TTY)
		if err != nil {
			return err
		}
		defer tty.Close()
	}
	if !term.IsTerminal(int(tty.Fd())) {
		return fmt.Errorf("%s: isn't TTY")
	}
	if err = get(); err != nil {
		return err
	}
	if flags.G {
		printRestoration()
	}
	if len(args) != 0 {
		if err = set(args); err != nil {
			return err
		}
	}
	if !flags.G {
		err = printSettings(flags.All)
	}
	return err
}

func printSettings(all bool) error {
	fmt.Print("speed ", baud(), " baud")
	if all {
		w, h, err := term.GetSize(int(tty.Fd()))
		if err != nil {
			return err
		}
		fmt.Print("; rows ", h, "; columns ", w)
	}
	fmt.Println(";")
	printFlags("lflags:", getLflag(), namedLFlags, all)
	printFlags("iflags:", getIflag(), namedIFlags, all)
	printFlags("oflags:", getOflag(), namedOFlags, all)
	printFlags("cflags:", getCflag(), namedCFlags, all)
	if all {
		printChars("cchars:", getCc())
	}
	return nil
}

func printChars(heading string, cc []uint8) {
	fmt.Print(heading)
	n := len(heading)
	indent := strings.Repeat(" ", n)
	s := new(strings.Builder)
	for _, entry := range namedVchars {
		if entry.vchar >= uint(len(cc)) {
			break
		}
		r := rune(cc[entry.vchar])
		s.Reset()
		fmt.Fprint(s, " ", entry.name, " = ")
		if r == 0 || r == 255 {
			fmt.Fprint(s, "<undef>")
		} else if r < ' ' {
			fmt.Fprintf(s, "^%c", r+'A'-1)
		} else if r == 127 {
			fmt.Fprint(s, "^?")
		} else {
			fmt.Fprint(s, r)
		}
		fmt.Fprint(s, ";")
		n += s.Len()
		if n >= 80 {
			fmt.Print("\n", indent)
			n = len(heading)
		}
		fmt.Print(s)
	}
	fmt.Println()
}

func printFlags(
	heading string,
	flags uint64,
	namedFlags []namedFlag,
	all bool,
) {
	indent := strings.Repeat(" ", len(heading))
	if flags == 0 && !all {
		return
	}
	fmt.Print(heading)
	n := len(heading)
	if heading == "cflags:" {
		s := getCSize()
		fmt.Print(" ", s)
		n += 1 + len(s)
	}
	s := new(strings.Builder)
	for _, entry := range namedFlags {
		s.Reset()
		if flags&entry.flag == entry.flag {
			fmt.Fprint(s, " ", entry.name)
		} else if all {
			fmt.Fprint(s, " -", entry.name)
		} else {
			continue
		}
		n += s.Len()
		if n >= 80 {
			fmt.Print("\n", indent)
			n = len(heading)
		}
		fmt.Print(s)
	}
	fmt.Println()
}
