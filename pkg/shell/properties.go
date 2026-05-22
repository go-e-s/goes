// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Properties struct {
	Args        []string
	Assignments []Assignment
	Heredocs    []Heredoc
	Redirs      []Redir
	Background  bool
	elabel,
	trace string
}

var Aliases map[string][]string

func NewProperties(input *Input) *Properties {
	prop := new(Properties)
	if len(input.name) > 0 {
		prop.elabel = fmt.Sprint(input.name, ":", input.lno)
		prop.trace = fmt.Sprint("+", prop.elabel, ">")
	} else {
		prop.trace = "+"
	}
	for s, ok := input.Pull(); ok; s, ok = input.Pull() {
		if a, ok := MatchAssignment(s); ok {
			prop.Assignments = append(prop.Assignments, a)
		} else if hd, ok := MatchHeredoc(s); ok {
			prop.Heredocs = append(prop.Heredocs, hd)
		} else if rd, ok := MatchRedir(s); ok {
			prop.Redirs = append(prop.Redirs, rd)
		} else if alias, ok := BuiltInAliases[s]; ok {
			input.Tokens = append(alias, input.Tokens...)
			// don't recurse matching arg0
			if s == input.Tokens[0] {
				break
			}
		} else if alias, ok = Aliases[s]; ok {
			input.Tokens = append(alias, input.Tokens...)
			if s == input.Tokens[0] {
				break
			}
		} else {
			prop.Args = []string{s}
			break
		}
	}
	return prop
}

// If available, returns the i'th argument, otherwise returns empty.
func (props *Properties) Arg(i int) string {
	var s string
	if i < len(props.Args) {
		s = props.Args[i]
	}
	return s
}

func (props *Properties) dir(ctx context.Context) string {
	parms := xcontext.Value(ctx, &Global)
	return GetReadOnlyValue[string](parms, "PWD")
}

func (props *Properties) Egress(err error, args ...any) error {
	if err != nil && props != nil && len(props.elabel) > 0 {
		if len(args) > 0 {
			err = xerrors.Label(err, args...)
		}
		err = xerrors.Label(err, props.elabel)
	}
	return err
}

func (props *Properties) expand(ctx context.Context) (
	altctx context.Context, args, env []string, err error,
) {
	parms := xcontext.Value(ctx, &Global)
	for _, arg := range props.Args {
		var more []string
		more, err = Expand(ctx, parms, arg, 0)
		if err == nil {
			args = append(args, more...)
		} else {
			break
		}
	}
	if len(props.Assignments) > 0 {
		altenv := maps.Clone(Env)
		for _, a := range props.Assignments {
			altenv[a.Key()] = ParmValue[string]{a.Value()}
		}
		altctx = xcontext.WithAlt(ctx, &Env, altenv)
	}
	altctx, err = props.pipeHeredocs(altctx)
	if err == nil {
		altctx, err = props.redirFiles(ctx)
	}
	return
}

func (props *Properties) pipeHeredocs(ctx context.Context) (
	context.Context, error,
) {
	for _, hd := range props.Heredocs {
		hdfd, err := hd.FD()
		if err != nil {
			return ctx, err
		}
		if hdfd == 1 || hdfd == 2 {
			// Ignore stdout/err heredocs
			continue
		} else if hdfd > 0 && (hdfd-3) > cap(ExtraFiles) {
			return ctx, xerrors.Range(hdfd)
		}
		pr, pw, err := os.Pipe()
		if err != nil {
			return ctx, err
		}
		WG.Go(func() {
			pw.WriteString(hd.Text())
			pw.Close()
		})
		if hdfd == 0 {
			ctx = xcontext.WithAlt(ctx, &os.Stdin, pr)
		} else {
			hdfd -= 3
			if len(ExtraFiles) < hdfd {
				ExtraFiles = ExtraFiles[:hdfd+1]
			}
			if ExtraFiles[hdfd] != nil {
				ExtraFiles[hdfd].Close()
			}
			ExtraFiles[hdfd] = pr
		}
	}
	return ctx, nil
}

func (props *Properties) closeSubject(ctx context.Context, rd Redir) (
	context.Context, error,
) {
	sub, err := rd.SubjectFD()
	if err == nil {
		switch sub {
		case 0:
			stdin := xcontext.Value(ctx, &os.Stdin)
			if stdin != nil {
				stdin.Close()
			}
			ctx = xcontext.WithAlt(ctx, &os.Stdin, nil)
		case 1:
			stdout := xcontext.Value(ctx, &os.Stdout)
			if stdout != nil {
				stdout.Close()
			}
			ctx = xcontext.WithAlt(ctx, &os.Stdout, nil)
		case 2:
			stderr := xcontext.Value(ctx, &os.Stdout)
			if stderr != nil {
				stderr.Close()
			}
			ctx = xcontext.WithAlt(ctx, &os.Stderr, nil)
		default:
			sub -= 3
			if sub >= len(ExtraFiles) || ExtraFiles[sub] == nil {
				err = xerrors.Invalid(sub)
			} else {
				ExtraFiles[sub].Close()
				ExtraFiles[sub] = nil
			}
		}
	}
	return ctx, err
}

func (props *Properties) dupSubject(ctx context.Context, rd Redir) (
	context.Context, error,
) {
	var dup *os.File
	sub, err := rd.SubjectFD()
	if err != nil {
		return ctx, err
	}
	obj, err := rd.ObjectFD()
	if err != nil {
		return ctx, err
	}
	if obj >= len(ExtraFiles)+3 {
		return ctx, xerrors.Invalid(obj)
	}
	switch sub {
	case 0:
		if obj < 3 {
			return ctx, xerrors.Invalid(obj)
		}
		dup = ExtraFiles[obj-3]
		ctx = xcontext.WithAlt(ctx, &os.Stdin, dup)
	case 1:
		if obj < 2 {
			return ctx, xerrors.Invalid(obj)
		}
		if obj == 2 {
			dup = xcontext.Value(ctx, &os.Stderr)
		} else {
			dup = ExtraFiles[obj-3]
		}
		ctx = xcontext.WithAlt(ctx, &os.Stdout, dup)
	case 2:
		if obj == 0 || obj == 2 {
			return ctx, xerrors.Invalid(obj)
		}
		if obj == 1 {
			dup = xcontext.Value(ctx, &os.Stdout)
		} else {
			dup = ExtraFiles[obj-3]
		}
		ctx = xcontext.WithAlt(ctx, &os.Stderr, dup)
	default:
		switch obj {
		case 0:
			ExtraFiles[sub-3] = xcontext.Value(ctx, &os.Stdin)
		case 1:
			ExtraFiles[sub-3] = xcontext.Value(ctx, &os.Stdout)
		case 2:
			ExtraFiles[sub-3] = xcontext.Value(ctx, &os.Stderr)
		default:
			ExtraFiles[sub-3] = ExtraFiles[obj-3]
		}
	}
	return ctx, err
}

func (props *Properties) openSubject(ctx context.Context, rd Redir) (
	context.Context, error,
) {
	sub, err := rd.SubjectFD()
	if err != nil {
		return ctx, err
	}
	if sub == 1 || sub == 2 {
		return ctx, xerrors.Invalid(sub)
	}
	if sub >= ExtraFilesCap+3 {
		return ctx, xerrors.Range(sub)
	}
	f, err := os.Open(rd.Word())
	if err != nil {
		return ctx, err
	}
	if sub == 0 {
		ctx = xcontext.WithAlt(ctx, &os.Stdin, f)
	} else {
		sub -= 3
		if sub >= len(ExtraFiles) {
			ExtraFiles = ExtraFiles[:sub+1]
		}
		ExtraFiles[sub] = f
	}
	return ctx, err
}

func (props *Properties) redirFiles(ctx context.Context) (
	context.Context, error,
) {
	var err error
	for _, rd := range props.Redirs {
		if rd.IsClose() {
			ctx, err = props.closeSubject(ctx, rd)
		} else if rd.IsDup() {
			ctx, err = props.dupSubject(ctx, rd)
		} else if rd.IsRead() {
			ctx, err = props.openSubject(ctx, rd)
		} else if rd.IsWrite() {
			ctx, err = props.writeSubject(ctx, rd)
		}
		if err != nil {
			break
		}
	}
	return ctx, err
}

func (props *Properties) writeSubject(ctx context.Context, rd Redir) (
	context.Context, error,
) {
	sub, err := rd.SubjectFD()
	if err != nil {
		return ctx, err
	}
	if sub == 0 {
		return ctx, xerrors.Invalid(sub)
	}
	if sub >= ExtraFilesCap+3 {
		return ctx, xerrors.Range(sub)
	}
	name := rd.Word()
	if Shell_C {
		if _, err = os.Stat(name); err == nil {
			return ctx, xerrors.Label(os.ErrExist, name)
		}
	}
	o := os.O_CREATE | os.O_WRONLY
	if rd.IsAppend() {
		o |= os.O_APPEND
	} else {
		o |= os.O_TRUNC
	}
	f, err := os.OpenFile(name, o, 0666)
	if err != nil {
		return ctx, err
	}
	if sub == 1 {
		ctx = xcontext.WithAlt(ctx, &os.Stdout, f)
	} else if sub == 2 {
		ctx = xcontext.WithAlt(ctx, &os.Stderr, f)
	} else {
		sub -= 3
		if sub >= len(ExtraFiles) {
			ExtraFiles = ExtraFiles[:sub+1]
		}
		ExtraFiles[sub] = f
	}
	return ctx, err
}

func (props *Properties) Filter(
	ctx context.Context, input *Input, stmt Statement,
) (Statement, error) {
	for len(input.Tokens) > 0 {
		switch input.Tokens[0] {
		case "&":
			props.Background = true
			fallthrough
		case ";":
			input.Skip(1)
			return stmt, nil
		case ";;", ";&":
			return stmt, nil
		case "&&":
			input.Skip(1)
			return NewAnd(ctx, input, stmt)
		case "||":
			input.Skip(1)
			return NewOr(ctx, input, stmt)
		case "|":
			input.Skip(1)
			return NewPipe(ctx, input, stmt)
		}
		if hd, ok := MatchHeredoc(input.Tokens[0]); ok {
			props.Heredocs = append(props.Heredocs, hd)
		} else if rd, ok := MatchRedir(input.Tokens[0]); ok {
			props.Redirs = append(props.Redirs, rd)
		} else {
			props.Args = append(props.Args, input.Tokens[0])
		}
		input.Skip(1)
	}
	return stmt, nil
}

func (props *Properties) Format(w fmt.State, verb rune) {
	if !w.Flag('#') {
		fmt.Fprint(w, props.trace)
		for _, a := range props.Assignments {
			fmt.Fprint(w, " ", a)
		}
		for _, rd := range props.Redirs {
			fmt.Fprint(w, " ", rd)
		}
		for _, hd := range props.Heredocs {
			fmt.Fprint(w, " ", hd)
		}
		if len(props.Args) > 0 {
			fmt.Fprint(w, " ")
		}
	}
	for i, arg := range props.Args {
		if i > 0 {
			fmt.Fprint(w, " ")
		}
		fmt.Fprint(w, arg)
	}
}

func (props *Properties) Incomplete(args ...any) error {
	return props.Egress(xerrors.ErrIncomplete, args...)
}

func (props *Properties) Invalid(args ...any) error {
	return props.Egress(xerrors.ErrInvalid, args...)
}

func (props *Properties) makeAssignments(ctx context.Context) error {
	var err error
	parms := xcontext.Value(ctx, &Global)
assignmentLoop:
	for _, a := range props.Assignments {
		var vs, x []string
		k := a.Key()
		v := a.Value()
		ao := ParmOverwrite
		if a.IsAppend() {
			ao = ParmAdd
		}
		if strings.HasPrefix(v, "(") && strings.HasSuffix(v, ")") {
			var tp TokenParser
			v = strings.TrimPrefix(v, "(")
			v = strings.TrimSuffix(v, ")")
			v = strings.TrimSpace(v)
			if tp.Parse(v) {
				err = props.Incomplete(k)
				break
			}
			for _, s := range tp.Tokens {
				x, err = Expand(ctx, parms, s, 0)
				if err != nil {
					err = props.Egress(err, k)
					break assignmentLoop
				} else {
					vs = append(vs, x...)
				}
			}
		} else if x, err := Expand(ctx, parms, v, 0); err != nil {
			err = props.Egress(err, k)
			break
		} else {
			vs = append(vs, x...)
		}
		if _, found := parms[k]; found {
			err = parms.Update(k, vs, ao)
		} else if _, found = Global[k]; found {
			err = Global.Update(k, vs, ao)
		} else if _, found = Env[k]; found {
			err = Env.Update(k, vs, ao)
		} else if n := len(vs); n == 0 {
			Global[k] = ParmValue[string]{""}
		} else if n == 1 {
			Global[k] = ParmValue[string]{strings.Clone(vs[0])}
		} else {
			Global[k] = ParmValue[string]{strings.Join(vs, " ")}
		}
		if err != nil {
			err = props.Egress(err, k)
			break
		}
	}
	return err
}

func (props *Properties) NotFound(args ...any) error {
	return props.Egress(xerrors.ErrNotFound, args...)
}

func (props *Properties) ScanHeredocs(ctx context.Context, input *Input) error {
	for _, hd := range props.Heredocs {
		if err := hd.Scan(ctx, input); err != nil {
			return props.Egress(err)
		}
	}
	return nil
}

func (props *Properties) String() string {
	return props.Arg(0)
}
