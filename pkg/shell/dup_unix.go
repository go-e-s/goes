// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix

package shell

import (
	"os"

	"golang.org/x/sys/unix"
)

func Dup2(f *os.File, to int) error {
	return unix.Dup2(int(f.Fd()), to)
}
