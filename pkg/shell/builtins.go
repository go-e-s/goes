// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/core-util/kill"
	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xflag"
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
	w := xcontext.Value(ctx, &os.Stdout)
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
	w := xcontext.Value(ctx, &os.Stdout)
	base := filepath.Base(args[1])
	if len(args) > 2 {
		base = strings.TrimSuffix(base, args[2])
	}
	fmt.Fprintln(w, base)
	return nil
}

func BuiltInBuiltIns(ctx context.Context, args []string) error {
	fmt.Fprint(xcontext.Value(ctx, &os.Stdout), BuiltInTable)
	return nil
}

func BuiltInChDir(ctx context.Context, args []string) error {
	parms := xcontext.Value(ctx, &Global)
	wd := GetReadOnlyValue[string](parms, "PWD")
	owd := GetReadOnlyValue[string](parms, "OLDPWD")
	if len(args) <= 1 {
		SetReadOnlyValue(parms, "OLDPWD", wd)
		SetReadOnlyValue(parms, "PWD", CurrentUser.HomeDir)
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
	w := xcontext.Value(ctx, &os.Stdout)
	for _, name := range args[1:] {
		fmt.Fprintln(w, filepath.Dir(name))
	}
	return nil
}

func BuiltInExec(ctx context.Context, args []string) error {
	if len(args) <= 1 {
		if f := xcontext.Value(ctx, &os.Stdin); f != os.Stdin {
			os.Stdin.Close()
			os.Stdin = f
		}
		if f := xcontext.Value(ctx, &os.Stdout); f != os.Stdout {
			os.Stdout.Close()
			os.Stdout = f
		}
		if f := xcontext.Value(ctx, &os.Stderr); f != os.Stderr {
			os.Stderr.Close()
			os.Stderr = f
		}
		return nil
	}
	if f := xcontext.Value(ctx, &os.Stdin); f != os.Stdin {
		os.Stdin.Close()
		if err := Dup2(f, 0); err != nil {
			return xerrors.Label(err, "stdin")
		}
	}
	if f := xcontext.Value(ctx, &os.Stdout); f != os.Stdout {
		os.Stdout.Close()
		if err := Dup2(f, 1); err != nil {
			return xerrors.Label(err, "stdout")
		}
	}
	if f := xcontext.Value(ctx, &os.Stderr); f != os.Stderr {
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
	w := xcontext.Value(ctx, &os.Stdout)
	keys := xmaps.Keys(Functions)
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s() %#v\n", k, Functions[k])
	}
	return nil
}

func BuiltInJobs(ctx context.Context, args []string) error {
	backgroundJobs(xcontext.Value(ctx, &os.Stdout))
	return nil
}

const BuiltInKillUsage xflag.UsageTextTemplate = `
usage:	{{.Name}} %JOB
	{{.Name}} [flags] PID...
Cancel the indexed job or signal the identified process.

{{flags .}}`

func BuiltInKill(ctx context.Context, args []string) error {
	if len(args) <= 1 {
		return xerrors.Incomplete("job or pid")
	}
	kill.Usage = BuiltInKillUsage
	if len(args) > 1 && strings.HasPrefix(args[1], "%") {
		job, err := strconv.ParseInt(args[1][1:], 10, 0)
		if err != nil {
			return err
		}
		return backgroundCancel(int(job))
	}
	return xerrors.Suppress(kill.Kill(ctx, args[1:]), flag.ErrHelp)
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

const BuiltInTypesetUsage xflag.UsageTextTemplate = `
usage: typeset [flags] [ + ] [ name[=value] ... ]
       export [flags] [ name[=value] ... ]
       float [flags] [ name[=value] ... ]
       integer [flags] [ name[=value] ... ]
       global [flags] [ name[=value] ... ]
       local [flags] [ name[=value] ... ]
       read-only [flags] [ name[=value] ... ]
Set or display attributes and values for shell parameters.

{{flags .}}`

func BuiltInTypeset(ctx context.Context, args []string) error {
	var tsf struct{ A, F, a, g, i, r, x bool }
	var parms Parms

	flags := flag.NewFlagSet("typeset", flag.ContinueOnError)
	flags.SetOutput(xcontext.Value(ctx, &os.Stderr))

	flagLabels := xflag.Labels{
		{"A", "Associative array parameter(s).", &tsf.A},
		{"F", "Floating point parameter(s).", &tsf.F},
		{"a", "Array parameter(s).", &tsf.a},
		{"g", "Global, shell scoped parameter(s).", &tsf.g},
		{"i", "Integer parameter(s).", &tsf.i},
		{"r", "Read-only parameter(s).", &tsf.r},
		{"x", "Exported parameter(s).", &tsf.x},
	}

	arg0 := args[0]
	switch arg0 {
	case "typeset":
		tsf.g = IsGlobalParms(parms)
	case "export":
		tsf.x = true
	case "float":
		tsf.F = true
	case "integer":
		tsf.i = true
	case "global":
		tsf.g = true
	case "local":
		tsf.g = false
	case "read-only":
		tsf.r = true
	}

	err := flagLabels.DefineIn(flags)
	if err != nil {
		return err
	}
	if err = BuiltInTypesetUsage.Parse(flags, args[1:]); err != nil {
		return err
	} else {
		args = flags.Args()
	}

	if tsf.g {
		parms = Global
	} else if tsf.x {
		parms = Env
	} else {
		parms = xcontext.Value(ctx, &Global)
	}

	var kind ParmKind
	if tsf.x {
		kind = ParmKindValue | ParmKindString
	} else {
		if tsf.r {
			kind |= ParmKindReadOnly
		}
		if tsf.a {
			kind |= ParmKindArray
		} else if tsf.A {
			kind |= ParmKindAssociation
		} else {
			kind |= ParmKindValue
		}
		if tsf.F {
			kind |= ParmKindFloat
		} else if tsf.i {
			kind |= ParmKindInt
		} else {
			kind |= ParmKindString
		}
	}

	if len(args) == 0 {
		w := xcontext.Value(ctx, &os.Stdout)
		keys := xmaps.Keys(parms)
		slices.Sort(keys)
		for _, k := range keys {
			fmt.Fprint(w, "typeset")
			if tsf.g {
				fmt.Fprint(w, " -g")
			} else if tsf.x {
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
