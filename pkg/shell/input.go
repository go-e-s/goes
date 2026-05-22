// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"golang.org/x/term"
)

const FuncCommandSeparator = "␤"

var EOS = errors.New("EndOfScript")

func FileIsTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

type prompter = func(context.Context, string) (string, error)

type Input struct {
	Tokens []string
	lno    uint
	name   string
	prompt prompter
}

type ScanHeredocser interface {
	ScanHeredocs(context.Context, *Input) error
}

func NewInput(name string, prompt prompter) *Input {
	return &Input{
		name:   name,
		prompt: prompt,
	}
}

func NewInputScript(name string, r io.Reader) *Input {
	sc := bufio.NewScanner(r)
	return NewInput(name, func(ctx context.Context, ps string) (
		string, error,
	) {
		return scanline(sc)
	})
}

func NewInputTerminal() *Input {
	if !FileIsTerminal(os.Stdin) {
		sc := bufio.NewScanner(os.Stdin)
		return NewInput("", func(ctx context.Context, ps string) (
			string, error,
		) {
			fmt.Print(ps)
			return scanline(sc)
		})
	}
	fd := int(os.Stdin.Fd())
	t := term.NewTerminal(os.Stdin, "goesh$ ")
	t.AutoCompleteCallback = AutoCompleteCallback
	return NewInput("", func(ctx context.Context, ps string) (
		string, error,
	) {
		t.SetPrompt(ps)
		// FIXME hack term.MakeRaw to ignore EOF
		//	if Goesh_i {
		//		termios.Cc[unix.VEOF] = 0
		// Also, make Readline context aware.
		orig, err := term.MakeRaw(fd)
		if err != nil {
			return "", err
		}
		defer term.Restore(fd, orig)
		return t.ReadLine()
	})
}

func (input *Input) Egress(err error) error {
	if err != nil && len(input.name) > 0 {
		err = xerrors.Label(err, input.name, input.lno)
	}
	return err
}

func (input *Input) FirstTokenIs(s string) bool {
	return len(input.Tokens) > 0 && input.Tokens[0] == s
}

func (input *Input) Heredocs(ctx context.Context, stmt Statement) error {
	var err error
	if v, ok := stmt.(ScanHeredocser); ok {
		err = input.Egress(v.ScanHeredocs(ctx, input))
	}
	return err
}

// Add tokens from quoted or continued lines of prompted input.
func (input *Input) More(ctx context.Context, ps string) error {
	var err error
	var s string
	var tp TokenParser
	for more := true; more; more = tp.Parse(s) {
		if err = ctx.Err(); err != nil {
			break
		}
		if len(tp.Tokens) > 0 {
			ps = PS(ctx, 2)
		}
		if s, err = input.Prompt(ctx, ps); err != nil {
			break
		}
	}
	input.Tokens = tp.Tokens
	return tp.Interrupted(err)
}

// Parse [Statement] from [input.Tokens] read by [input.More].
func (input *Input) Parse(ctx context.Context, ps string) (
	Statement, error,
) {
	var stmt Statement
	var err error
	for len(input.Tokens) == 0 {
		if err = input.More(ctx, ps); err != nil {
			return nil, input.Egress(err)
		}
	}
	props := NewProperties(input)
	arg0 := props.String()
	switch arg0 {
	case "", ":", "{", "}", ";;", ";&", "do", "done",
		"then", "else", "elif", "esac", "fi":
		return NoOp{props}, nil
	case "((":
		return NewExpression(ctx, input, props)
	case "!":
		stmt, err = NewNot(ctx, input, props)
	case "case":
		stmt, err = NewCase(ctx, input, props)
	case "command":
		stmt = NewCommand(props)
	case "eval":
		stmt = NewEval(props)
	case "for":
		stmt, err = NewForLoop(ctx, input, props)
	case "function", "()":
		stmt, err = NewAnonymousFunction(ctx, input, props)
	case "if":
		stmt, err = NewIf(ctx, input, props)
	case "source":
		stmt = NewSource(props)
	case "until":
		stmt, err = NewLoop(ctx, input, props)
	case "while":
		stmt, err = NewLoop(ctx, input, props)
	default:
		if input.FirstTokenIs("()") {
			if arg0 == "function" {
				stmt, err =
					NewAnonymousFunction(ctx, input, props)
			} else {
				props.Args = append(props.Args, "()")
				input.Skip(1)
				stmt, err = NewFunction(ctx, input, props)
			}
		} else if f, ok := Functions[arg0]; ok {
			stmt = NewFunctionCall(f, props)
		} else if bi, ok := BuiltIns[arg0]; ok {
			stmt = NewBuiltIn(bi, props)
		} else {
			stmt = NewCommand(props)
		}
	}
	if err == nil {
		stmt, err = props.Filter(ctx, input, stmt)
	}
	return stmt, input.Egress(err)
}

func (input *Input) Prompt(ctx context.Context, ps string) (
	string, error,
) {
	s, err := input.prompt(ctx, ps)
	if err == nil {
		input.lno += 1
	}
	return s, err
}

func (input *Input) Pull() (s string, ok bool) {
	if ok = len(input.Tokens) > 0; ok {
		s = input.Tokens[0]
		input.Skip(1)
	}
	return
}

func (input *Input) Reset() {
	input.Tokens = input.Tokens[:0]
}

func (input *Input) Skip(n int) {
	input.Tokens = input.Tokens[n:]
}

func (input *Input) String() string {
	if len(input.name) == 0 {
		return "+"
	}
	return fmt.Sprint("+", input.name, ":", input.lno, ">")
}

func scanline(sc *bufio.Scanner) (s string, err error) {
	if sc.Scan() {
		s = sc.Text()
	} else if err = sc.Err(); err == nil {
		err = EOS
	}
	return
}
