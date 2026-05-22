// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
)

type NoOp struct{ props *Properties }

func NewNoOp(props *Properties) NoOp {
	return NoOp{props}
}

func (noop NoOp) Exec(ctx context.Context) (err error) {
	if len(noop.props.Args) == 0 {
		err = noop.props.makeAssignments(ctx)
	} else if noop.props.Args[0] == ":" {
		_, _, _, err = noop.props.expand(ctx)
	}
	return
}

func (noop NoOp) Format(w fmt.State, verb rune) {
	noop.props.Format(w, verb)
}

func (noop NoOp) String() string {
	return noop.props.String()
}
