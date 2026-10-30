// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2024 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !unix

package pty

import "github.com/platinasystems/goes/v2/pkg/xerrors"

// pty is only available on Unix systems.
func Feature(ctx context.Context, args []string) error {
	return xerrors.ErrUnavailable
}
