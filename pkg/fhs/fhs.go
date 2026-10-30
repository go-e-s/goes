// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2024 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Filesystem Hierarchy Standard
//
//   - <https://en.wikipedia.org/wiki/Filesystem_Hierarchy_Standard>
//   - <https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/FileSystemOverview/FileSystemOverview.html#//apple_ref/doc/uid/TP40010672-CH2-SW14>
//   - <https://man.freebsd.org/cgi/man.cgi?hier>
package fhs

import (
	"path/filepath"
	"runtime"
	"strings"
)

const FHS = iota

// Cache has non-essential, ephemeral data.
func Cache() string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return "/Library/Caches"
	}
	return "/var/cache"
}

// Config has persistent configuration.
func Config(program_path string) string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return "/Library/Application Support"
	case "freebsd":
		if IsUsrLocal(program_path) {
			return "/usr/local/etc"
		}
		return "/etc"

	}
	if IsOpt(program_path) {
		return "/etc/opt"
	}
	return "/etc"
}

// Data has essential, persistent data.
func Data(program_path string) string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return "/Library/Application Support"
	case "freebsd":
		if IsUsrLocal(program_path) {
			return "/usr/local/share"
		}
		return "/usr/share"
	}
	if IsUsrLocal(program_path) {
		return "/usr/local/share"
	} else if IsOpt(program_path) {
		return "/opt/share"
	}
	return "/usr/share"
}

func IsOpt(program_path string) bool {
	return strings.HasPrefix(program_path, filepath.FromSlash("/opt"))
}

func IsUsrLocal(program_path string) bool {
	return strings.HasPrefix(program_path, filepath.FromSlash("/usr/local"))
}

// RunTime has non-essential, ephemeral runtime files and other objects,
// such as sockets and named pipes.
func RunTime() string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return "/Library/Application Support"
	}
	return "/var/run"
}

// State persists between application restarts,
//
//   - actions history (logs, history, recently used files, …)
//
//   - current state of the application that can be reused on a restart
//     (view, layout, open files, undo history, …)
func State(program_path string) string {
	switch runtime.GOOS {
	case "darwin", "ios", "freebsd":
		return "/var/lib"

	}
	if IsUsrLocal(program_path) {
		return "/var/local"
	} else if IsOpt(program_path) {
		return "/var/opt"
	}
	return "/var/lib"
}
