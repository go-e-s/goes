// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package daemons

import (
	"fmt"
	"os"
)

// This returns select variables from the current environment that are
// daemon appropriate.
//
//   - AppData
//   - LocalAppData
//   - home
//   - HOME
//   - SUDO_USER
//   - SUDO_UID
//   - SUDO_GID
//   - TMPDIR
//   - USERPROFILE
//   - XDG_CACHE_HOME
//   - XDG_CONFIG_DIRS
//   - XDG_CONFIG_HOME
//   - XDG_DATA_DIRS
//   - XDG_DATA_HOME
//   - XDG_RUNTIME_DIR
//   - XDG_STATE_HOME
func Env() []string {
	env := []string{
		Path(),
	}
	for _, name := range []string{
		"AppData",
		"LocalAppData",
		"home",
		"HOME",
		"SUDO_USER",
		"SUDO_UID",
		"SUDO_GID",
		"TMPDIR",
		"USERPROFILE",
		"XDG_CACHE_HOME",
		"XDG_CONFIG_DIRS",
		"XDG_CONFIG_HOME",
		"XDG_DATA_DIRS",
		"XDG_DATA_HOME",
		"XDG_RUNTIME_DIR",
		"XDG_STATE_HOME",
	} {
		if val, ok := os.LookupEnv(name); ok {
			env = append(env, fmt.Sprint(name, "=", val))
		}
	}
	return env
}
