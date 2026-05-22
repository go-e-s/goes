// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// This package provides a POSIX compliant command line interpreter; see,
// https://pubs.opengroup.org/onlinepubs/9799919799/utilities/V3_chap02.html
package shell

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xflag"
)

const Elipsis = "…"

const ShellUsage xflag.UsageTextTemplate = `
usage: {{.Name}} [flags] [command_file [argument...]]
       {{.Name}} -c [flags] “command_string” [command_name [argument...]]
       {{.Name}} -i [flags] 2>“file”
       {{.Name}} -s [flags] [argument...]
POSIX-compliant command line interpreter.

{{flags .}}`

var (
	Shell_c,
	Shell_i,
	Shell_s bool
)

var (
	Shell_a,
	Shell_C,
	Shell_e,
	Shell_f,
	Shell_I,
	Shell_m,
	Shell_n,
	Shell_u,
	Shell_v,
	Shell_x bool
)

var FlagLabels = xflag.Labels{
	{"c", `
Read commands from first operand instead of standard input.
Special parameter 0 will be set from the “command_name” operand
and the positional parameters ($1, $2, etc.)  set from the
remaining argument operands.`[1:], &Shell_c},
	{"i", `
Force the shell to behave interactively,
even if stdin or stderr isn't a terminal.`[1:], &Shell_i},
	{"s", `
Read commands from stdin sfter setting positional arguments.`[1:], &Shell_s},
	{"a", "Export all variables assigned to.", &Shell_a},
	{"C", `Don't overwrite existing files with “>”.`, &Shell_C},
	{"e", `
If not interactive, exit immediately if any untested command fails.
The exit status of a command is considered to be explicitly tested
if the command is used to control an if, elif, while, or until;
or if the command is the left hand operand of an “&&” or “||”
operator.`[1:], &Shell_e},
	{"f", "Disable pathname expansion.", &Shell_f},
	{"I", "Ignore EOF's from input when interactive.", &Shell_I},
	{"m", `
Turn on job control.
(set automatically when interactive)`[1:], &Shell_m},
	{"n", `
Dry-run, read and parse commands but do not execute them.`[1:], &Shell_n},
	{"u", `
Write a message to standard error when attempting to expand
a variable that is not set, and if the shell is not interactive,
exit immediately.`[1:], &Shell_u},
	{"v", `
The shell writes its input to standard error as it is read.`[1:], &Shell_v},
	{"x", `
Write each command to standard error (preceded by a ‘+ ’)
before it is executed.`[1:], &Shell_x},
}

var CurrentUser *user.User

var (
	ErrInvalidUnicode   = errors.New("invalid-unicode")
	ErrInvalidQuotation = errors.New("invalid-quotation")
	ErrReadOnly         = errors.New("read-only")
)

const ExtraFilesCap = 12

var ExtraFiles []*os.File

var (
	TestLog  = func(args ...any) {}
	TestLogf = func(format string, arg ...any) {}
	Trace    = log.New(io.Discard, "", 0)
)

var WG sync.WaitGroup

type Statement interface {
	Exec(context.Context) error
	fmt.Formatter
	fmt.Stringer
}

func AutoCompleteCallback(s string, i int, r rune) (string, int, bool) {
	return "", 0, false
}

func Feature(ctx context.Context, args []string) error {
	var input *Input

	arg0 := "goesh" // FIXME
	flags := flag.NewFlagSet(arg0, flag.ContinueOnError)
	flags.SetOutput(xcontext.Value(ctx, &os.Stderr))

	err := FlagLabels.DefineIn(flags)
	if err != nil {
		return err
	}
	err = ShellUsage.Parse(flags, args)
	if err != nil {
		return err
	} else {
		args = flags.Args()
	}
	if Shell_x {
		Trace.SetOutput(os.Stdout)
	}

	Env = make(Parms)
	for _, keqv := range os.Environ() {
		if eq := strings.Index(keqv, "="); eq > 0 {
			k, v := keqv[:eq], keqv[eq+1:]
			Env[k] = ParmValue[string]{v}
		}
	}

	ExtraFiles = make([]*os.File, 0, ExtraFilesCap)

	if CurrentUser, err = user.Current(); err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}

	Global = make(Parms)
	SetReadOnlyValue(Global, "$", int64(os.Getpid()))
	SetReadOnlyValue(Global, "PPID", int64(os.Getppid()))
	SetReadOnlyValue(Global, "0", flag.CommandLine.Name())
	SetReadOnlyValue(Global, "#", int64(len(args)))
	SetReadOnlyArray(Global, "@", args)
	SetReadOnlyValue(Global, "?", int64(0))
	SetReadOnlyValue(Global, "PWD", wd)
	SetReadOnlyValue(Global, "OLDPWD", CurrentUser.HomeDir)

	if _, ok := Env["HOME"]; !ok {
		SetReadOnlyValue(Global, "HOME", CurrentUser.HomeDir)
	}
	if _, ok := Env["USER"]; !ok {
		SetReadOnlyValue(Global, "USER", CurrentUser.Name)
	}

	switch {
	case Shell_c:
		if len(args) == 0 {
			return xerrors.Incomplete("command_string")
		}
		r := strings.NewReader(args[0])
		arg0 := "c-flag"
		if len(args) > 1 {
			arg0 = args[1]
		}
		SetReadOnlyValue(Global, "0", arg0)
		input = NewInputScript(arg0, r)
	case Shell_i:
		Shell_e = false
		input = NewInputTerminal()
	case len(args) > 0:
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		arg0 := filepath.Base(f.Name())
		args = args[1:]
		SetReadOnlyValue(Global, "0", arg0)
		SetReadOnlyValue(Global, "#", int64(len(args)))
		SetReadOnlyArray(Global, "@", args)
		input = NewInputScript(arg0, f)
	case FileIsTerminal(os.Stdin) && FileIsTerminal(os.Stderr):
		Shell_e = false
		input = NewInputTerminal()
		defer fmt.Println()
	case Shell_s:
		fallthrough
	default:
		input = NewInputScript("", os.Stdin)
	}
	defer WG.Wait()
	return Shell(ctx, input)
}

func Shell(ctx context.Context, input *Input) error {
	stderr := xcontext.Value(ctx, &os.Stderr)
	parms := xcontext.Value(ctx, &Global)
	for {
		stmt, err := input.Parse(ctx, PS(ctx, 1))
		if err != nil {
			if errors.Is(err, EOS) || errors.Is(err, io.EOF) {
				return nil
			}
			if Shell_e {
				return err
			}
			fmt.Fprintln(stderr, err)
			continue
		}
		Trace.Println(stmt)
		if err = input.Heredocs(ctx, stmt); err != nil {
			if errors.Is(err, EOS) || errors.Is(err, io.EOF) {
				return nil
			}
			if Shell_e {
				return err
			}
			fmt.Fprintln(stderr, err)
			continue
		}
		if Shell_n {
			continue
		}
		sc := int64(0)
		if err = stmt.Exec(ctx); err != nil {
			if rc, ok := xerrors.UnwrappedReturnCode(err); ok {
				sc = int64(rc)
			} else if Shell_e {
				return err
			} else if _, ok := xerrors.UnwrappedExitCode(err); ok {
				return err
			} else {
				fmt.Fprintln(stderr, err)
				sc = 1
			}
		}
		SetReadOnlyValue(parms, "?", sc)
	}
}
