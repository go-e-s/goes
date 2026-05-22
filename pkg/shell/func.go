// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
)

type Function struct {
	props *Properties
	body  Statement
}

var Functions map[string]*Function

type AnonymousFunction struct {
	f *Function
}

func NewAnonymousFunction(
	ctx context.Context, input *Input, props *Properties,
) (
	AnonymousFunction, error,
) {
	f, err := NewFunction(ctx, input, props)
	if err != nil {
		f.props.Args = []string{"_"}
	}
	return AnonymousFunction{f}, err
}

func (af AnonymousFunction) Exec(ctx context.Context) error {
	ctx, args, _, err := af.f.props.expand(ctx)
	if err == nil {
		err = af.f.body.Exec(funcparms(ctx, args))
	}
	return err
}

func (af AnonymousFunction) Format(w fmt.State, verb rune) {
	fmt.Fprint(w, af.f.props.trace)
	fmt.Fprint(w, " ", af.f.props.Args[0])
	fmt.Fprintln(w)
	fmt.Fprint(w, af.f.body)
	for _, arg := range af.f.props.Args[1:] {
		fmt.Fprint(w, " ", arg)
	}
	for _, a := range af.f.props.Assignments {
		fmt.Fprint(w, " ", a)
	}
	for _, rd := range af.f.props.Redirs {
		fmt.Fprint(w, " ", rd)
	}
	for _, hd := range af.f.props.Heredocs {
		fmt.Fprint(w, " ", hd)
	}
}

func (af AnonymousFunction) String() string {
	return af.f.props.String()
}

func NewFunction(ctx context.Context, input *Input, props *Properties) (
	*Function, error,
) {
	const ps = "function> "
	var err error
	first, err := input.Parse(ctx, ps)
	if err != nil {
		return nil, err
	}
	if first == nil {
		return nil, props.Incomplete("function")
	}
	f := &Function{
		props: props,
		body:  first,
	}
	if f.body.String() == "{" {
		seq, err := NewSequence(ctx, input, "function> ",
			props, first, "}")
		if err != nil {
			return f, err
		}
		last := seq.Last()
		if last == nil {
			return f, props.Incomplete("sequence")
		}
		if last.String() != "}" {
			return f, props.Invalid("end-of-sequnce")
		}
		f.body = seq
	}
	return f, err
}

func (f *Function) Exec(ctx context.Context) error {
	if Functions == nil {
		Functions = make(map[string]*Function)
	}
	Functions[f.String()] = f
	return nil
}

func (f *Function) Format(w fmt.State, verb rune) {
	f.props.Format(w, verb)
	if seq, ok := f.body.(*Sequence); ok {
		fmt.Fprintln(w)
		fmt.Fprint(w, seq)
	} else {
		fmt.Fprint(w, f.body)
	}
}

func (f *Function) ScanHeredocs(ctx context.Context, input *Input) error {
	return f.props.ScanHeredocs(ctx, input)
}

func (f *Function) String() string {
	return f.props.String()
}

type FunctionCall struct {
	f     *Function
	props *Properties
}

func NewFunctionCall(f *Function, props *Properties) FunctionCall {
	props.Assignments = append(f.props.Assignments, props.Assignments...)
	props.Heredocs = append(f.props.Heredocs, props.Heredocs...)
	props.Redirs = append(f.props.Redirs, props.Redirs...)
	return FunctionCall{f, props}
}

func (fc FunctionCall) Exec(ctx context.Context) error {
	ctx, args, _, err := fc.props.expand(ctx)
	if err != nil {
		return err
	}
	ctx = funcparms(ctx, args)
	if !fc.props.Background {
		return fc.f.body.Exec(ctx)
	}
	backgroundGo(ctx, args, func(bgctx context.Context) error {
		return fc.f.body.Exec(bgctx)
	})
	return nil
}

func (fc FunctionCall) Format(w fmt.State, verb rune) {
	fc.props.Format(w, verb)
}

func (fc FunctionCall) String() string {
	return fc.props.String()
}

func funcparms(ctx context.Context, args []string) context.Context {
	parms := xcontext.Value(ctx, &Global)
	local := make(Parms)
	pwd := GetReadOnlyValue[string](parms, "PWD")
	oldpwd := GetReadOnlyValue[string](parms, "OLDPWD")
	SetReadOnlyValue(local, "?", int64(0))
	SetReadOnlyValue(local, "0", args[0])
	SetReadOnlyValue(local, "#", int64(len(args[1:])))
	SetReadOnlyArray(local, "@", args[1:])
	SetReadOnlyValue(local, "PWD", pwd)
	SetReadOnlyValue(local, "OLDPWD", oldpwd)
	return xcontext.WithAlt(ctx, &Global, local)
}
