// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2024 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// XDG Base Directory Specification
// https://specifications.freedesktop.org/basedir-spec/latest/
package xdg

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/xos"
)

const PathListSeparatorString = string(os.PathListSeparator)

// CacheHome has non-essential, ephemeral data.
func CacheHome() string {
	s := os.Getenv("XDG_CACHE_HOME")
	if len(s) > 0 {
		return s
	}
	switch runtime.GOOS {
	case "darwin", "ios":
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, "Library/Caches")
		}
	case "plan9":
		if s = os.Getenv("home"); len(s) > 0 {
			s = filepath.Join(s, "lib", "cache")
		}
	case "windows":
		if s = WindowsAppDataLocal(); len(s) > 0 {
			s = filepath.Join(s, "cache")
		}
	default:
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, ".cache")
		}
	}
	return s
}

func ConfigDirs() (dirs []string) {
	if s, ok := os.LookupEnv("XDG_CONFIG_DIRS"); ok {
		dirs = strings.Split(s, PathListSeparatorString)
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		dirs = []string{
			"/Library/Application Support",
			"/Library/Preferences",
		}
	} else if runtime.GOOS == "plan9" {
		return []string{"/lib"}
	} else if runtime.GOOS == "windows" {
		if s := WindowsProgramData(); len(s) > 0 {
			dirs = append(dirs, s)
		}
		if s := WindowsAppDataRoaming(); len(s) > 0 {
			dirs = append(dirs, s)
		}
	} else {
		dirs = []string{"/etc/xdg"}
	}
	return
}

// ConfigHome has persistent configuration.
func ConfigHome() string {
	s := os.Getenv("XDG_CONFIG_HOME")
	if len(s) > 0 {
		return s
	}
	switch runtime.GOOS {
	case "darwin", "ios":
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, "Library/Application Support")
		}
	case "plan9":
		if s = os.Getenv("home"); len(s) > 0 {
			s = filepath.Join(s, "lib")
		}
	case "windows":
		s = WindowsAppDataLocal()
	default:
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, ".config")
		}
	}
	return s
}

func DataDirs() (dirs []string) {
	if s, ok := os.LookupEnv("XDG_DATA_DIRS"); ok {
		dirs = strings.Split(s, PathListSeparatorString)
	} else if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		dirs = []string{"/Library"}
	} else if runtime.GOOS == "plan9" {
		dirs = []string{"/lib"}
	} else if runtime.GOOS == "windows" {
		if s := WindowsAppDataRoaming(); len(s) > 0 {
			dirs = append(dirs, s)
		}
		if s := WindowsProgramData(); len(s) > 0 {
			dirs = append(dirs, s)
		}
	} else {
		dirs = []string{"/usr/local/share", "/usr/share"}
	}
	return
}

// DataHome has essential, persistent data.
func DataHome() string {
	s := os.Getenv("XDG_DATA_HOME")
	if len(s) > 0 {
		return s
	}
	switch runtime.GOOS {
	case "darwin", "ios":
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, "Library")
		}
	case "plan9":
		if s = os.Getenv("home"); len(s) > 0 {
			s = filepath.Join(s, "lib")
		}
	case "windows":
		s = WindowsAppDataLocal()
	default:
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, ".local/share")
		}
	}
	return s
}

// RunTimeDir has non-essential, ephemeral runtime files and other objects,
// such as sockets and named pipes.
func RunTimeDir() string {
	s := os.Getenv("XDG_RUNTIME_DIR")
	if len(s) > 0 {
		return s
	}
	switch runtime.GOOS {
	case "darwin", "ios":
		return os.TempDir()
	case "plan9":
	case "windows":
		s = WindowsAppDataLocal()
	default:
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, ".local/run")
		}
	}
	return s
}

// StateHome persists between application restarts,
//
//   - actions history (logs, history, recently used files, …)
//
//   - current state of the application that can be reused on a restart
//     (view, layout, open files, undo history, …)
func StateHome() string {
	s := os.Getenv("XDG_STATE_HOME")
	if len(s) > 0 {
		return s
	}
	switch runtime.GOOS {
	case "darwin", "ios":
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, "Library/Application Support")
		}
	case "plan9":
		if s = os.Getenv("home"); len(s) > 0 {
			s = filepath.Join(s, "lib", "state")
		}
	case "windows":
		s = WindowsAppDataLocal()
	default:
		if s = xos.SudoUserHome(); len(s) > 0 {
			s = filepath.Join(s, ".local/state")
		}
	}
	return s
}

func WindowsAppDataLocal() string {
	if s := os.Getenv("LocalAppData"); len(s) > 0 {
		return s
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "AppData", "Local")
	}
	return ""
}

func WindowsAppDataRoaming() string {
	if s := os.Getenv("AppData"); len(s) > 0 {
		return s
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "AppData", "Roaming")
	}
	return ""
}

func WindowsProgramData() string {
	if s := os.Getenv("ProgramData"); len(s) > 0 {
		return s
	}
	if s := os.Getenv("ALLUSERSPROFILE"); len(s) > 0 {
		return s
	}
	if s := os.Getenv("SystemDrive"); len(s) > 0 {
		return filepath.Join(s, "ProgramData")
	}
	return ""
}
