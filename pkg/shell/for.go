// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

func NewForLoop(ctx context.Context, input *Input, props *Properties) (
	*Loop, error,
) {
	var err error
	loop := &Loop{props: props}
	if len(input.Tokens) == 0 {
		return nil, xerrors.Incomplete("for")
	}
	if input.Tokens[0] == "((" {
		loop.condition, err = NewForIteration(ctx, input)
	} else {
		loop.condition, err = NewForList(ctx, input, props)
	}
	if err == nil {
		err = loop.inputBody(ctx, input, "for-body> ")
	}
	return loop, err
}

type ForIteration struct {
	Init,
	Condition,
	Modifier []string
	initialized bool
}

func NewForIteration(ctx context.Context, input *Input) (Statement, error) {
	const ps = "iteration> "
	if s, ok := input.Pull(); !ok {
		return nil, xerrors.Incomplete("for-iteration")
	} else if s != "((" {
		return nil, xerrors.Invalid("for-iteration")
	}
	it := new(ForIteration)
	for {
		if s, ok := input.Pull(); !ok {
			if err := input.More(ctx, ps); err != nil {
				return it, err
			}
		} else if s == ";" {
			break
		} else {
			it.Init = append(it.Init, s)
		}
	}
	for {
		if s, ok := input.Pull(); !ok {
			if err := input.More(ctx, ps); err != nil {
				return it, err
			}
		} else if s == ";" {
			break
		} else {
			it.Condition = append(it.Condition, s)
		}
	}
	for {
		if s, ok := input.Pull(); !ok {
			if err := input.More(ctx, ps); err != nil {
				return it, err
			}
		} else if s == "))" {
			break
		} else {
			it.Modifier = append(it.Modifier, s)
		}
	}
	return it, nil
}

func (it *ForIteration) Exec(ctx context.Context) error {
	return xerrors.Unsupported("iteration")
}

func (it *ForIteration) Format(w fmt.State, verb rune) {
	fmt.Fprint(w, "((")
	for _, s := range it.Init {
		fmt.Fprint(w, " ", s)
	}
	fmt.Fprint(w, ";")
	for _, s := range it.Condition {
		fmt.Fprint(w, " ", s)
	}
	fmt.Fprint(w, ";")
	for _, s := range it.Modifier {
		fmt.Fprint(w, " ", s)
	}
	fmt.Fprint(w, " ))")
}

func (*ForIteration) String() string {
	return "iteration"
}

type ForList struct {
	parm string
	items,
	xitems []string
	expanded bool
}

func NewForList(
	ctx context.Context, input *Input, props *Properties,
) (*ForList, error) {
	var short_form bool
	s, ok := input.Pull()
	if !ok {
		return nil, xerrors.Incomplete("for")
	}
	fl := &ForList{
		parm: s,
	}
	s, ok = input.Pull()
	if !ok || s == ";" {
		fl.items = append(fl.items, "$@")
		return fl, nil
	} else if strings.HasPrefix(s, "(") {
		s = strings.TrimPrefix(s, "(")
		if strings.HasSuffix(s, ")") {
			s = strings.TrimSuffix(s, ")")
			if len(s) > 0 {
				items := strings.Fields(s)
				fl.items = append(fl.items, items...)
			}
			return fl, nil
		}
		if len(s) > 0 {
			fl.items = append(fl.items, s)
		}
		short_form = true
	} else if s != "in" {
		return fl, xerrors.Invalid(s)
	}
	for {
		if s, ok = input.Pull(); !ok {
			break
		}
		if short_form {
			if strings.HasSuffix(s, ")") {
				s = strings.TrimSuffix(s, ")")
				if len(s) > 0 {
					fl.items = append(fl.items, s)
				}
				break
			}
		} else if s == ";" {
			break
		}
		fl.items = append(fl.items, s)
	}
	return fl, nil
}

func (fl *ForList) Exec(ctx context.Context) error {
	parms := xcontext.Value(ctx, &Global)
	if !fl.expanded {
		fl.expanded = true
		for _, item := range fl.items {
			more, err := Expand(ctx, parms, item, 0)
			if err != nil {
				return err
			}
			fl.xitems = append(fl.xitems, more...)
		}
	}
	if len(fl.xitems) == 0 {
		return xerrors.ReturnCode(1)
	}
	parms[fl.parm] = ParmValue[string]{fl.xitems[0]}
	fl.xitems = fl.xitems[1:]
	return nil
}

func (fl *ForList) Format(w fmt.State, verb rune) {
	fmt.Fprint(w, fl.parm, " in")
	for _, item := range fl.items {
		fmt.Fprint(w, " ", item)
	}
}

func (fl *ForList) String() string {
	return "for-list"
}
