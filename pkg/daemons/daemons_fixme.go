// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !android && !linux && !darwin && !ios && !netbsd && !openbsd

package daemons

import (
	"os"
	"runtime"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

func List() ([]*os.Process, error) {
	return nil, xerrors.FIXME(runtime.GOOS)
}
