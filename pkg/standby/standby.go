// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package standby

import (
	"context"

	"github.com/platinasystems/goes/v2/pkg/goes"
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "STANDBY"
	err := flagset.Parse(args[1:], `
usage: STANDBY
Wait for a context interrupt or termination signal.
This will hold container open for interactive “kubectl exec ...”.`)
	if err == nil {
		<-ctx.Done()
		err = ctx.Err()
	}
	return err
}
