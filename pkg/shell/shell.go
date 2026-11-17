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

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

var Flags struct {
	// Special parameter 0 will be set from the “command_name” operand
	// and the positional parameters ($1, $2, etc.)  set from the
	// remaining argument operands.
	Command     bool `flag:"c" usage:"Read commands from first operand instead of standard input."`
	Interactive bool `flag:"i" usage:"Interactive even if stdin or stderr isn't a terminal.`
	StdInScript bool `flag:"s"usage:"Read commands from stdin after setting positional arguments."`
	ExportAll   bool `flag:"a", "Export all variables assigned to."`
	NoOverwrite bool `flag:"C" usage:"Redirect won't overwrite existing files.”`
	// The exit status of a command is considered to be explicitly tested
	// if the command is used to control an if, elif, while, or until; or
	// if the command is the left hand operand of an “&&” or “||”
	// operator.
	ExitOnError    bool `flag:"e" usage:"If not interactive, exit immediately if any untested command fails."`
	DontExpandPath bool `flag:"f" usage:"Disable pathname expansion."`
	IgnoreEOF      bool `flag:"I" usage:"Ignore EOF's from input when interactive."`
	WithJobControl bool `flag:"m" usage:"Script with job control."`
	DryRun         bool `flag:"n" usage:"Dry-run, read and parse commands but don't execute."`
	ExitOnUnsetVar bool `flag:"u" usage:"Error on expand of unset var."`
	CopyInput      bool `flag:"v" usage:"Copy input to standard error as it is read."`
	Trace          bool `flag:"x" usage:"Trace commands to stderr preceded by a ‘+ ’."`
}

var Uid, Gid, Euid, Egid int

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

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&Flags)
	flagset.Label = "SHELL"
	err := flagset.Parse(args[1:], `
usage: SHELL [-flags] [command_file [argument...]]
       SHELL -c [-flags] “command_string” [command_name [argument...]]
       SHELL -i [-flags] 2>“file”
       SHELL -s [-flags] [argument...]
POSIX-compliant command line interpreter.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	Env = make(Parms)
	for _, keqv := range os.Environ() {
		if eq := strings.Index(keqv, "="); eq > 0 {
			k, v := keqv[:eq], keqv[eq+1:]
			Env[k] = ParmValue[string]{v}
		}
	}

	ExtraFiles = make([]*os.File, 0, ExtraFilesCap)

	Uid = os.Getuid()
	Gid = os.Getgid()
	Euid = os.Geteuid()
	Egid = os.Getegid()

	wd, err := os.Getwd()
	if err != nil {
		return err
	}

	if u, err := user.Current(); err == nil {
		Env["USER"] = ParmValue[string]{u.Name}
		Env["HOME"] = ParmValue[string]{u.HomeDir}
	} else {
		if Uid == 0 {
			Env["USER"] = ParmValue[string]{"root"}
		}
		if h, ok := os.LookupEnv("HOME"); ok {
			Env["HOME"] = ParmValue[string]{h}
		} else if Uid == 0 {
			Env["HOME"] = ParmValue[string]{wd}
		}
	}

	Global = make(Parms)
	SetReadOnlyValue(Global, "$", int64(os.Getpid()))
	SetReadOnlyValue(Global, "PPID", int64(os.Getppid()))
	SetReadOnlyValue(Global, "0", flag.CommandLine.Name())
	SetReadOnlyValue(Global, "#", int64(len(args)))
	SetReadOnlyArray(Global, "@", args)
	SetReadOnlyValue(Global, "?", int64(0))
	SetReadOnlyValue(Global, "PWD", wd)
	if h, ok := Env["HOME"]; ok {
		SetReadOnlyValue(Global, "OLDPWD", h.String())
	} else {
		SetReadOnlyValue(Global, "OLDPWD", wd)
	}

	switch {
	case Flags.Command:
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
	case Flags.Interactive:
		Flags.ExitOnError = false
		input = NewInputTerminal()
	case len(args) > 0:
		if args[0] == "-" {
			SetReadOnlyValue(Global, "0", args[0])
			input = NewInputScript("", os.Stdin)
		} else if f, err := os.Open(args[0]); err != nil {
			return err
		} else {
			defer f.Close()
			arg0 := filepath.Base(f.Name())
			args = args[1:]
			SetReadOnlyValue(Global, "0", arg0)
			input = NewInputScript(arg0, f)
		}
	case FileIsTerminal(os.Stdin):
		Flags.ExitOnError = false
		SetReadOnlyValue(Global, "0", "sh")
		input = NewInputTerminal()
		defer fmt.Println()
	case Flags.StdInScript:
		fallthrough
	default:
		SetReadOnlyValue(Global, "0", "-")
		input = NewInputScript("", os.Stdin)
	}
	defer WG.Wait()
	SetReadOnlyValue(Global, "#", int64(len(args)))
	SetReadOnlyArray(Global, "@", args)
	return Shell(ctx, input)
}

func Shell(ctx context.Context, input *Input) error {
	stderr := xcontext.Stderr(ctx)
	parms := xcontext.Value(ctx, &Global)
	for {
		stmt, err := input.Parse(ctx, PS(ctx, 1))
		if err != nil {
			if errors.Is(err, EOS) || errors.Is(err, io.EOF) {
				return nil
			}
			if Flags.ExitOnError {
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
			if Flags.ExitOnError {
				return err
			}
			fmt.Fprintln(stderr, err)
			continue
		}
		if Flags.DryRun {
			continue
		}
		sc := int64(0)
		if err = stmt.Exec(ctx); err != nil {
			if rc, ok := xerrors.UnwrappedReturnCode(err); ok {
				sc = int64(rc)
			} else if Flags.ExitOnError {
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
