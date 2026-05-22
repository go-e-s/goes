// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Expression struct {
	props *Properties
}

func NewExpression(
	ctx context.Context, input *Input, prop *Properties,
) (Statement, error) {
	x := Expression{prop}
	for {
		s, ok := input.Pull()
		if !ok {
			err := input.More(ctx, "expression> ")
			if err != nil {
				return x, err
			}
			continue
		}
		prop.Args = append(prop.Args, s)
		if s == "))" {
			break
		}
	}
	return x, nil
}

func (x Expression) Format(w fmt.State, verb rune) {
	x.props.Format(w, verb)
}

func (x Expression) Exec(context.Context) error {
	return xerrors.Unsupported("expression")
}

func (Expression) String() string {
	return "expression"
}
