// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/core-util/kill"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xmaps"
)

//go:embed builtin-table.txt
var BuiltInTable string

type BuiltInFeature = func(context.Context, []string) error

type BuiltIn struct {
	props   *Properties
	feature BuiltInFeature
}

func NewBuiltIn(f BuiltInFeature, props *Properties) BuiltIn {
	return BuiltIn{props, f}
}

func (bi BuiltIn) Exec(ctx context.Context) error {
	ctx, args, _, err := bi.props.expand(ctx)
	if err == nil {
		err = bi.feature(ctx, args)
	}
	return err
}

func (bi BuiltIn) Format(w fmt.State, verb rune) {
	bi.props.Format(w, verb)
}

func (bi BuiltIn) String() string {
	return bi.props.String()
}

//go:generate sh -c "go run ./builtin-table > builtin-table.txt"
var BuiltIns = map[string]BuiltInFeature{
	".":          nil,
	"alias":      BuiltInAlias,
	"basename":   BuiltInBasename,
	"builtins":   BuiltInBuiltIns,
	"cd":         BuiltInChDir,
	"command":    nil,
	"declare":    BuiltInTypeset,
	"dirname":    BuiltInDirname,
	"eval":       nil,
	"exec":       BuiltInExec,
	"exit":       BuiltInExit,
	"export":     BuiltInTypeset,
	"false":      BuiltInFalse,
	"float":      BuiltInTypeset,
	"functions":  BuiltInFunctions,
	"global":     BuiltInTypeset,
	"integer":    BuiltInTypeset,
	"jobs":       BuiltInJobs,
	"kill":       BuiltInKill,
	"local":      BuiltInTypeset,
	"read-only":  BuiltInTypeset,
	"return":     BuiltInReturn,
	"source":     nil,
	"true":       BuiltInTrue,
	"typeset":    BuiltInTypeset,
	"unfunction": BuiltInUnfunction,
	"unset":      BuiltInUnset,
}

var BuiltInAliases = map[string][]string{
	".": []string{"source"},
}

func fprintAlias(w io.Writer, k string, v []string) {
	fmt.Fprint(w, k, "='")
	for i, s := range v {
		if i > 0 {
			fmt.Fprint(w, " ")
		}
		fmt.Fprint(w, s)
	}
	fmt.Fprintln(w, "'")
}

func BuiltInAlias(ctx context.Context, args []string) error {
	w := xcontext.Stdout(ctx)
	if len(args) <= 1 {
		for k, v := range BuiltInAliases {
			fprintAlias(w, k, v)
		}
		for k, v := range Aliases {
			fprintAlias(w, k, v)
		}
		return nil
	}
	a, ok := MatchAssignment(args[1])
	if !ok {
		return xerrors.Invalid(args[1])
	}
	if Aliases == nil {
		Aliases = make(map[string][]string)
	}
	Aliases[a.Key()] = strings.Fields(a.Value())
	return nil
}

func BuiltInBasename(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return xerrors.Incomplete("name")
	}
	w := xcontext.Stdout(ctx)
	base := filepath.Base(args[1])
	if len(args) > 2 {
		base = strings.TrimSuffix(base, args[2])
	}
	fmt.Fprintln(w, base)
	return nil
}

func BuiltInBuiltIns(ctx context.Context, args []string) error {
	fmt.Fprint(xcontext.Stdout(ctx), BuiltInTable)
	return nil
}

func BuiltInChDir(ctx context.Context, args []string) error {
	parms := xcontext.Value(ctx, &Global)
	wd := GetReadOnlyValue[string](parms, "PWD")
	owd := GetReadOnlyValue[string](parms, "OLDPWD")
	if len(args) == 0 {
		if h, ok := Env["HOME"]; ok {
			SetReadOnlyValue(parms, "OLDPWD", wd)
			SetReadOnlyValue(parms, "PWD", h.String())
		}
		return nil
	}
	if args[1] == "-" {
		SetReadOnlyValue(parms, "OLDPWD", wd)
		SetReadOnlyValue(parms, "PWD", owd)
		return nil
	}
	d := args[1]
	if !filepath.IsAbs(d) {
		d = filepath.Clean(filepath.Join(wd, d))
	}
	fi, err := os.Stat(d)
	if err != nil {
		return err
	} else if !fi.IsDir() {
		return xerrors.Invalid(d)
	}
	SetReadOnlyValue(parms, "OLDPWD", wd)
	SetReadOnlyValue(parms, "PWD", d)
	return nil
}

func BuiltInDirname(ctx context.Context, args []string) error {
	w := xcontext.Stdout(ctx)
	for _, name := range args[1:] {
		fmt.Fprintln(w, filepath.Dir(name))
	}
	return nil
}

func BuiltInExec(ctx context.Context, args []string) error {
	if len(args) <= 1 {
		if f := xcontext.Stdin(ctx); f != os.Stdin {
			os.Stdin.Close()
			os.Stdin = f
		}
		if f := xcontext.Stdout(ctx); f != os.Stdout {
			os.Stdout.Close()
			os.Stdout = f
		}
		if f := xcontext.Stderr(ctx); f != os.Stderr {
			os.Stderr.Close()
			os.Stderr = f
		}
		return nil
	}
	if f := xcontext.Stdin(ctx); f != os.Stdin {
		os.Stdin.Close()
		if err := Dup2(f, 0); err != nil {
			return xerrors.Label(err, "stdin")
		}
	}
	if f := xcontext.Stdout(ctx); f != os.Stdout {
		os.Stdout.Close()
		if err := Dup2(f, 1); err != nil {
			return xerrors.Label(err, "stdout")
		}
	}
	if f := xcontext.Stderr(ctx); f != os.Stderr {
		os.Stderr.Close()
		if err := Dup2(f, 2); err != nil {
			return xerrors.Label(err, "stderr")
		}
	}
	env := xcontext.Value(ctx, &Env)
	return Exec(args[1], args[2:], env.Environ())
}

func BuiltInExit(ctx context.Context, args []string) error {
	if len(args) <= 1 {
		return xerrors.ExitCode(0)
	}
	return xerrors.ParseExitCode(args[1])
}

func BuiltInFalse(ctx context.Context, args []string) error {
	return xerrors.ReturnCode(1)
}

func BuiltInFunctions(ctx context.Context, args []string) error {
	w := xcontext.Stdout(ctx)
	keys := xmaps.Keys(Functions)
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s() %#v\n", k, Functions[k])
	}
	return nil
}

func BuiltInJobs(ctx context.Context, args []string) error {
	backgroundJobs(xcontext.Stdout(ctx))
	return nil
}

func BuiltInKill(ctx context.Context, args []string) error {
	if len(args) > 1 && strings.HasPrefix(args[1], "%") {
		job, err := strconv.ParseInt(args[1][1:], 10, 0)
		if err != nil {
			return err
		}
		return backgroundCancel(int(job))
	}
	return kill.Feature(ctx, args)
}

func BuiltInReturn(ctx context.Context, args []string) error {
	if len(args) <= 2 {
		return xerrors.ReturnCode(0)
	}
	return xerrors.ParseReturnCode(args[1])
}

func BuiltInTrue(ctx context.Context, args []string) error {
	return nil
}

func BuiltInTypeset(ctx context.Context, args []string) error {
	var flags struct {
		Map      bool `flag:"A" usage:"Associative array parameter(s)."`
		Float    bool `flag:"F" usage:"Floating point parameter(s)."`
		Array    bool `flag:"a" usage:"Array parameter(s)."`
		Global   bool `flag:"g" usage:"Global, shell scoped parameter(s)."`
		Integer  bool `flag:"i" usage:"Integer parameter(s)."`
		ReadOnly bool `flag:"r" usage:"Read-only parameter(s)."`
		Export   bool `flag:"x" usage:"Exported parameter(s)."`
	}
	var parms Parms
	switch args[0] {
	case "typeset":
		flags.Global = IsGlobalParms(parms)
	case "export":
		flags.Export = true
	case "float":
		flags.Float = true
	case "integer":
		flags.Integer = true
	case "global":
		flags.Global = true
	case "local":
		flags.Global = false
	case "read-only":
		flags.ReadOnly = true
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	err := flagset.Parse(args[1:], `
usage: typeset [flags] [ + ] [ name[=value] ... ]
       export [flags] [ name[=value] ... ]
       float [flags] [ name[=value] ... ]
       integer [flags] [ name[=value] ... ]
       global [flags] [ name[=value] ... ]
       local [flags] [ name[=value] ... ]
       read-only [flags] [ name[=value] ... ]
Set or display attributes and values for shell parameters.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if flags.Global {
		parms = Global
	} else if flags.Export {
		parms = Env
	} else {
		parms = xcontext.Value(ctx, &Global)
	}

	var kind ParmKind
	if flags.Export {
		kind = ParmKindValue | ParmKindString
	} else {
		if flags.ReadOnly {
			kind |= ParmKindReadOnly
		}
		if flags.Array {
			kind |= ParmKindArray
		} else if flags.Map {
			kind |= ParmKindAssociation
		} else {
			kind |= ParmKindValue
		}
		if flags.Float {
			kind |= ParmKindFloat
		} else if flags.Integer {
			kind |= ParmKindInt
		} else {
			kind |= ParmKindString
		}
	}

	if len(args) == 0 {
		w := xcontext.Stdout(ctx)
		keys := xmaps.Keys(parms)
		slices.Sort(keys)
		for _, k := range keys {
			fmt.Fprint(w, "typeset")
			if flags.Global {
				fmt.Fprint(w, " -g")
			} else if flags.Export {
				fmt.Fprint(w, " -x")
			}
			parm := parms[k]
			for _, s := range parm.Typeset() {
				fmt.Fprint(w, " ", s)
			}
			fmt.Fprint(w, " ", k, "=")
			ss := parm.Strings()
			if len(ss) > 1 {
				fmt.Fprint(w, "( ")
			}
			for i, s := range ss {
				if i > 0 {
					fmt.Fprint(w, " ")
				}
				fmt.Fprint(w, BackSlashEscape(s))
			}
			if len(ss) > 1 {
				fmt.Fprint(w, " )")
			}
			fmt.Fprintln(w)
		}
		return nil
	}
	for _, arg := range args {
		if a, ok := MatchAssignment(arg); ok {
			var tp TokenParser
			k := a.Key()
			if tp.Parse(a.Value()) {
				err = xerrors.Invalid(k)
			} else {
				parms[k], err = kind.Parse(tp.Tokens)
				if err != nil {
					err = xerrors.Label(err, k)
				}
			}
		} else if parms[arg], err = kind.Parse(nil); err != nil {
			err = xerrors.Label(err, arg)
		}
		if err != nil {
			break
		}
	}
	return err
}

func BuiltInUnfunction(ctx context.Context, args []string) error {
	for _, k := range args[1:] {
		if _, ok := Functions[k]; ok {
			delete(Functions, k)
		} else {
			return xerrors.NotFound(k)
		}
	}
	return nil
}

func BuiltInUnset(ctx context.Context, args []string) error {
	parms := xcontext.Value(ctx, &Global)
	for _, k := range args[1:] {
		if _, ok := parms[k]; ok {
			delete(parms, k)
		} else if _, ok = Global[k]; ok {
			delete(Global, k)
		} else if _, ok = Env[k]; ok {
			delete(Env, k)
		} else {
			return xerrors.NotFound(k)
		}
	}
	return nil
}
