// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"io"
)

type Eval struct{ props *Properties }

func NewEval(props *Properties) Eval {
	return Eval{props}
}

func (ev Eval) Exec(ctx context.Context) error {
	ctx, args, _, err := ev.props.expand(ctx)
	if err != nil {
		return err
	}
	input := &Input{
		Tokens: args[1:],
		lno:    1,
		name:   "eval",
		prompt: func(context.Context, string) (string, error) {
			return "", io.EOF
		},
	}
	stmt, err := input.Parse(ctx, "eval> ")
	if err == nil {
		err = stmt.Exec(ctx)
	}
	return err
}

func (ev Eval) Format(w fmt.State, verb rune) {
	ev.props.Format(w, verb)
}

func (ev Eval) String() string {
	return ev.props.String()
}
