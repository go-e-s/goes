// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package sync

import (
	"context"

	"github.com/platinasystems/goes/v2/pkg/goes"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "SYNC"
	err := flagset.Parse(args[1:], `
usage: SYNC
Force changed blocks to disk, update the super block.`)
	if err == nil {
		err = Sync()
	}
	return err
}
