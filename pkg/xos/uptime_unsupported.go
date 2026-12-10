// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !unix

package xos

import "github.com/go-e-s/goes/v3/pkg/xerrors"

func Uptime() (string, error) {
	return "", xerrors.ErrUnsupported
}
