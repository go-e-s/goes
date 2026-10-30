// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package program

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

func BuildInfo() (*debug.BuildInfo, error) {
	return buildinfo()
}

func BuildInfoString() (string, error) {
	var s string
	bi, err := buildinfo()
	if err == nil {
		s = bi.String()
	}
	return s, err
}

var buildinfo = sync.OnceValues(func() (*debug.BuildInfo, error) {
	var err error
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		err = xerrors.Unavailable("build-info")
	}
	return bi, err
})

// Main module w/in [BuildInfo]
func MainModule() (*debug.Module, error) {
	bi, err := BuildInfo()
	if err != nil {
		return nil, err
	}
	m := &bi.Main
	if m.Replace != nil {
		m = m.Replace
	}
	return m, err
}

// Main package name w/in [BuidInfo]
func MainPackageName() string { return mainPackageName() }

var mainPackageName = sync.OnceValue(func() string {
	const major = "^v[1-9][0-9]*$"
	bi, err := BuildInfo()
	if err != nil {
		return filepath.Base(Path())
	}
	name := filepath.Base(bi.Path)
	if t, err := regexp.MatchString(major, name); err != nil {
		name = err.Error()
	} else if t {
		name = filepath.Base(filepath.Dir(bi.Path))
	}
	return name
})

// [MainModule] Path + "@" + MainVersion.
func MainReference() (string, error) {
	var s string
	mm, err := MainModule()
	if err == nil {
		s = mm.Path + "@" + mm.Version
	}
	return s, err
}

// [MainModule] Version.
func MainVersion() (string, error) {
	var s string
	mm, err := MainModule()
	if err == nil {
		s = mm.Version
	}
	return s, err
}

func Path() string {
	s, err := os.Executable()
	if err != nil {
		s = os.Args[0]
	}
	if ś, err := filepath.EvalSymlinks(s); err == nil {
		s = ś
	}
	return s
}
