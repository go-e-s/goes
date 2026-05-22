// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix

package shell

import "golang.org/x/sys/unix"

func Exec(arg0 string, args, env []string) error {
	return unix.Exec(arg0, args, env)
}
