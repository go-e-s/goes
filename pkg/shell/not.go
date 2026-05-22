// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Not struct {
	*Properties
	stmt Statement
}

func NewNot(ctx context.Context, input *Input, prop *Properties) (
	Statement, error,
) {
	ps := prop.String() + "! "
	stmt, err := input.Parse(ctx, ps)
	if err != nil {
		return nil, err
	}
	return &Not{prop, stmt}, nil
}

func (not *Not) Exec(ctx context.Context) error {
	err := not.stmt.Exec(ctx)
	if err == nil {
		return xerrors.ReturnCode(1)
	}
	return nil
}
