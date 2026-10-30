// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"flag"
	"fmt"
	"os/exec"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

var BuiltInFeatures goes.Features

type Command struct{ props *Properties }

func NewCommand(props *Properties) Command {
	return Command{props}
}

func (c Command) Exec(ctx context.Context) error {
	var job int
	ctx, args, env, err := c.props.expand(ctx)
	if err != nil {
		return err
	}
	if c.props.Background {
		ctx, job = backgroundContext(ctx, c.props.Args)
	}
	arg0 := args[0]
	if _, ok := BuiltInFeatures[arg0]; ok {
		arg0 = program.Path()
	} else {
		args = args[1:]
	}
	cmd := exec.CommandContext(ctx, arg0, args...)
	cmd.Stdin = xcontext.Stdin(ctx)
	cmd.Stdout = xcontext.Stdout(ctx)
	cmd.Stderr = xcontext.Stderr(ctx)
	cmd.ExtraFiles = ExtraFiles
	cmd.Dir = c.props.dir(ctx)
	cmd.Env = env
	if c.props.Background {
		WG.Go(func() {
			backgroundDone(job, cmd.Run())
		})
	} else {
		err = xerrors.Suppress(cmd.Run(), flag.ErrHelp)
	}
	return err
}

func (c Command) Format(w fmt.State, verb rune) {
	c.props.Format(w, verb)
}

func (c Command) String() string {
	return c.props.String()
}
