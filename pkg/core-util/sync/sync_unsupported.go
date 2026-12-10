// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !unix || aix || dragonfly || illumos || solaris

package sync

import "github.com/go-e-s/goes/v3/pkg/xerrors"

func Sync() error {
	return xerrors.ErrUnsupported
}
