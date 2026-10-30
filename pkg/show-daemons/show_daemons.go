// Copyright © 2026 Tom Grennan. All rights reserved.

package show_daemons

import (
	"context"
	"os"

	"github.com/platinasystems/goes/v2/pkg/daemons"
	"github.com/platinasystems/goes/v2/pkg/goes"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "SHOW=DAEMONS"
	err := flagset.Parse(args[1:], `
usage: SHOW-DAEMONS
Print detached daemons.`)
	if err == nil {
		err = daemons.DoAll(ctx, func(*os.Process) error {
			return nil
		})
	}
	return err
}
