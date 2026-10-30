// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xos

import (
	"os"
	"os/user"
)

// If “$SUDO_USER” isn't empty, return its home instead of current user.
func SudoUserHome() string {
	var s string
	if uname := os.Getenv("SUDO_USER"); len(uname) > 0 {
		if u, err := user.Lookup(uname); err == nil {
			s = u.HomeDir
		}
	} else {
		s, _ = os.UserHomeDir()
	}
	return s
}
