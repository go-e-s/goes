// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package goes

import (
	"encoding"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/daemons"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xexec"
	"github.com/platinasystems/goes/v2/pkg/xos"
)

const CompleteTag = "-complete"

var PrimaryFlags struct {
	Complete bool `flag:"complete" usage:"Last arg."`
	Version  bool `flag:"version" usage:"Print then exit."`
}

var RedirectionFlags struct {
	Append bool   `flag:"append-file" usage:"Instead of truncate output."`
	Daemon bool   `flag:"daemon" usage:"Detached process w/ logged output."`
	Errata string `flag:"errata-file" usage:"Instead of stderr."`
	Input  string `flag:"input-file" usage:"Instead of stdin."`
	Tee    bool   `flag:"tee-file" usage:"Print to file AND stdout."`
	Log    bool   `flag:"log" usage:"Print output and errata to system."`
	Output string `flag:"output-file" usage:"Instead of stdout."`
}

type FlagSet struct {
	*flag.FlagSet
	// Complete hyphenated flag.
	CompleteFlag func(*flag.Flag, string) []string
	// Complete post flag, positional parameter.
	// Default is to [CompleteFile] with the last parm.
	CompleteParm func([]string) []string
	// If not empty, the matching LABEL(s) of the first
	// [FlagSet.Parse] usage string are replaced with the
	// [flag.FlagSet.Name].
	Label string
}

var firstFlagSet *FlagSet

// Returns a new [FlagSet] wrapped [flag.Flagset]
// w/ [flag.ContinueOnError] [flag.ErrorHandling],
// [io.Discard] output,
// and a stubbed [flag.FlagSet.Usage].
// If this is the first new FlagSet,
// add [PrimaryFlags] and [PrinterFlags].
// Also, if this isn't a KO app,
// add [Dir] and [RedirectionFlags].
func NewFlagSet(name string) *FlagSet {
	flagset := &FlagSet{
		FlagSet: flag.NewFlagSet(name, flag.ContinueOnError),
	}
	flagset.SetOutput(io.Discard)
	flagset.Usage = func() {}
	if firstFlagSet == nil {
		firstFlagSet = flagset
		flagset.Struct(&PrimaryFlags)
		flagset.Struct(&PrinterFlags)
		if !program.IsKoApp() {
			flagset.Struct(&Dir)
			flagset.Struct(&RedirectionFlags)
		}
	}
	return flagset
}

// Called from [FlagSet.Parse] when args[0] is [CompleteTag].
func (flagset *FlagSet) Complete(args []string) error {
	var c []string
	if n := len(args); n == 0 || !strings.HasPrefix(args[0], "-") {
		c = flagset.CompleteParm(args)
	} else if strings.HasPrefix(args[n-1], "-") {
		if s := strings.TrimLeft(args[n-1], "-"); len(s) == 0 {
			c = flagset.CompleteFlagName(s)
		} else if eq := strings.Index(s, "="); eq >= 0 {
			// FIXME complete -NAME=VALUE
		} else if f := flagset.Lookup(s); f == nil {
			c = flagset.CompleteFlagName(s)
		} else if isBool(f) {
			c = flagset.CompleteParm(args[n:])
		} else {
			c = flagset.CompleteFlag(f, "")
		}
	} else if n == 1 {
		c = flagset.CompleteParm(args)
	} else if strings.HasPrefix(args[n-2], "-") {
		if s := strings.TrimLeft(args[n-2], "-"); len(s) == 0 {
			c = flagset.CompleteParm(args[n-2:])
		} else if f := flagset.Lookup(s); f == nil || isBool(f) {
			c = flagset.CompleteParm(args[n-1:])
		} else {
			c = flagset.CompleteFlag(f, args[n-1])
		}
	} else {
		for {
			if len(args) == 0 || !strings.HasPrefix(args[0], "-") {
				c = flagset.CompleteParm(args)
				break
			}
			if s := strings.TrimLeft(args[0], "-"); len(s) == 0 {
				c = flagset.CompleteParm(args)
				break
			} else if eq := strings.Index(s, "="); eq >= 0 {
				args = args[1:]
			} else if f := flagset.Lookup(s); f == nil {
				break
			} else if isBool(f) {
				args = args[1:]
			} else {
				args = args[2:]
			}
		}
	}
	return xerrors.Completions(c)
}

func (flagset *FlagSet) CompleteFlagName(s string) (c []string) {
	flagset.VisitAll(func(f *flag.Flag) {
		if strings.HasPrefix(f.Name, s) {
			c = append(c, "-"+f.Name)
		}
	})
	return c
}

// [FlagSet.FlagSet.PrintDefaults] to [fmt.State]
func (flagset *FlagSet) Format(w fmt.State, verb rune) {
	flagset.SetOutput(w)
	flagset.PrintDefaults()
}

// If theis is the first [FlagSet] and arg[0] is [CompleteTag],
// return results of [Flagset.Complete].
// Otherwise, call the wrapped [flag.FlagSet.Parse].
// If that returns [flag.ErrHelp],
// return an [xerrors.UsageErr] wrapping the remaining arguments.
func (flagset *FlagSet) Parse(args []string, usage ...any) error {
	if flagset == firstFlagSet && len(args) > 0 &&
		(args[0] == "-complete" || args[0] == "--complete") {
		args = args[1:]
		PrimaryFlags.Complete = true
	}
	if PrimaryFlags.Complete {
		if flagset.CompleteFlag == nil {
			flagset.CompleteFlag = defaultCompleteFlag
		}
		if flagset.CompleteParm == nil {
			flagset.CompleteParm = defaultCompleteParm
		}
		return flagset.Complete(args)
	}
	err := flagset.FlagSet.Parse(args)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			return err
		}
		if len(usage) == 0 {
			usage = []any{"usage: ", flagset.Name(), " [-flags]\n\n"}
			sb := new(strings.Builder)
			flagset.SetOutput(sb)
			flagset.PrintDefaults()
			usage = append(usage, sb.String())
		} else {
			s, ok := usage[0].(string)
			if ok && len(flagset.Label) > 0 {
				usage[0] = strings.Replace(s, flagset.Label,
					flagset.Name(), -1)
			}
		}
		return xerrors.UsageErr(usage)
	}
	if RedirectionFlags.Daemon {
		a := flagset.Args()
		if len(a) == 0 {
			return xerrors.Incomplete("command")
		}
		cmd := exec.Command(program.Path(),
			append([]string{"-log"}, a...)...)
		cmd.Stdin = nil
		cmd.Stdout = nil
		cmd.Stderr = nil
		cmd.Args[0] = program.MainPackageName()
		cmd.Env = daemons.Env()
		cmd.Dir = daemons.WorkingDirectory
		attr, err := xexec.DaemonSysProcAttr()
		if err != nil {
			return err
		}
		cmd.SysProcAttr = attr
		if err = cmd.Start(); err != nil {
			return err
		}
		if err = cmd.Process.Release(); err == nil {
			os.Exit(0)
		}
		return err
	}
	if PrimaryFlags.Version {
		s, err := program.MainVersion()
		if err == nil {
			err = xerrors.UsageErr{s}
		}
		return err
	}
	if flagset != firstFlagSet {
		return nil
	}
	if !program.IsKoApp() {
		if len(RedirectionFlags.Input) > 0 {
			f, err := os.Open(RedirectionFlags.Input)
			if err != nil {
				return err
			}
			os.Stdin = f
			closers = append(closers, os.Stdin)
		}
		if RedirectionFlags.Log {
			fout, err := xos.RedirectLog(&os.Stdout)
			if err != nil {
				return err
			}
			ferr, err := xos.RedirectLog(&os.Stderr)
			if err != nil {
				return err
			}
			closers = append(closers, os.Stdout, os.Stderr)
			Go(fout)
			Go(ferr)
		} else {
			var rd xos.RedirectFile
			if RedirectionFlags.Append {
				rd |= xos.RedirectAppend
			}
			if RedirectionFlags.Tee {
				rd |= xos.RedirectTee
			}
			if len(RedirectionFlags.Errata) > 0 {
				ferr, err := rd.
					File(&os.Stderr, RedirectionFlags.Errata)
				if err != nil {
					return nil
				}
				closers = append(closers, os.Stderr)
				Go(ferr)
			}
			if len(RedirectionFlags.Output) > 0 {
				fout, err := rd.
					File(&os.Stdout, RedirectionFlags.Output)
				if err != nil {
					return nil
				}
				closers = append(closers, os.Stdout)
				wg.Go(fout)
			}
		}
	}
	if ferr, err := xos.NewlineTerminator(&os.Stderr); err != nil {
		return err
	} else {
		closers = append(closers, os.Stderr)
		Go(ferr)
	}
	if fout, err := xos.NewlineTerminator(&os.Stdout); err != nil {
		return err
	} else {
		closers = append(closers, os.Stdout)
		wg.Go(fout)
	}
	return nil
}

func defaultCompleteFlag(f *flag.Flag, s string) []string {
	return complete.File(s)
}

func defaultCompleteParm(parms []string) []string {
	n := len(parms)
	if n == 0 {
		return complete.File("")
	}
	last := parms[n-1]
	if last == "-" {
		return nil
	}
	return complete.File(last)
}

// Define flags for all, or specified, exported fields with these types having
// both "flag" and usage "tags" w/in the pointed to struct.
//   - bool
//   - int, int64, uint, uint64
//   - string
//   - [time.Duration]
//   - func()
//     That's called though [flag.FlagSet.BoolFunc] if true.
//   - func(bool) error
//     That's also called though [flag.FlagSet.BoolFunc]
//     with parse bool value.
//   - func(string) error
//     That's called though [flag.FlagSet.Func].
//   - [encoding.TextMarshaler]
//     That also has an address that's a [encoding.TextUnmarshaler]
//
// e.g.
//
//	flags := struct {
//		Config  string `flag:"c" usage:"Configuration file."`
//		Quiet   func() `flag:"q" usage:"Suppress errata."
//		Verbose func() `flag:"v" usage:"Verbose logging."`
//	} {
//		Config: "~/.PROGRAM.rc",
//		Quiet: xlog.Errata.Mute,
//		Verbose: xlog.Info.Unmute,
//	}
//	CommandLine.Struct(&flags)
//
// This will panic if structptr isn't a struct pointer
// and if any exported, "flag" and "usage" tagged field
// is an unsupported type.
func (fs *FlagSet) Struct(structptr any, fields ...string) {
	pt := reflect.TypeOf(structptr)
	if pt.Kind() != reflect.Pointer {
		panic("isn't pointer")
	}
	et := pt.Elem()
	if et.Kind() != reflect.Struct {
		panic("isn't struct")
	}
	v := reflect.ValueOf(structptr).Elem()
	for ft := range et.Fields() {
		usage := ft.Tag.Get("usage")
		name := ft.Tag.Get("flag")
		if len(name) == 0 || len(usage) == 0 {
			continue
		}
		if len(fields) > 0 && slices.Index(fields, ft.Name) < 0 {
			continue
		}
		fv := v.FieldByName(ft.Name)
		if !fv.IsValid() || !fv.CanAddr() || !fv.CanInterface() {
			continue
		}
		fvi := fv.Interface()
		fpi := fv.Addr().Interface()
		switch t := fvi.(type) {
		case bool:
			fs.BoolVar(fpi.(*bool), name, t, usage)
		case time.Duration:
			fs.DurationVar(fpi.(*time.Duration), name, t, usage)
		case int:
			fs.IntVar(fpi.(*int), name, t, usage)
		case int64:
			fs.Int64Var(fpi.(*int64), name, t, usage)
		case string:
			fs.StringVar(fpi.(*string), name, t, usage)
		case uint:
			fs.UintVar(fpi.(*uint), name, t, usage)
		case uint64:
			fs.Uint64Var(fpi.(*uint64), name, t, usage)
		case func():
			fs.BoolFunc(name, usage, func(s string) error {
				v, err := strconv.ParseBool(s)
				if v {
					t()
				}
				return err
			})
		case func(bool) error:
			fs.BoolFunc(name, usage, func(s string) error {
				v, err := strconv.ParseBool(s)
				if err == nil {
					err = t(v)
				}
				return err
			})
		case func(string) error:
			fs.Func(name, usage, t)
		case encoding.TextMarshaler:
			p := fpi.(encoding.TextUnmarshaler)
			fs.TextVar(p, name, t, usage)
		default:
			panic(ft.Type.Name())
		}
	}
}

func isBool(f *flag.Flag) bool {
	if f == nil {
		return false
	}
	_, t := f.Value.(interface {
		flag.Value
		IsBoolFlag() bool
	})
	return t
}
