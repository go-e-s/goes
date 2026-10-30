// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build android || linux || netbsd

package daemons

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

// PIDs with matching /proc/*/exe and /dev/null stdin.
func List(context.Context) ([]*os.Process, error) {
	var pids []int

	thisPid := os.Getpid()
	thisProg := program.Path()
	isKoApp := program.IsKoApp()

	procexes, err := filepath.Glob("/proc/*/exe")
	if err != nil {
		return nil, xerrors.Label(err, "glob")
	}

	for _, procexe := range procexes {
		var pid int
		var s string
		procdir := filepath.Dir(procexe)
		_, err = fmt.Sscan(filepath.Base(procdir), &pid)
		if err != nil || pid == thisPid {
			continue
		}
		if s, err = filepath.
			EvalSymlinks(procexe); err != nil || s != thisProg {
			continue
		}
		procfd0 := filepath.Join(procdir, "fd", "0")
		if s, err = filepath.
			EvalSymlinks(procfd0); err != nil || s != os.DevNull {
			continue
		}
		if isKoApp {
			pids = append(pids, pid)
			continue
		}
		procfd1 := filepath.Join(procdir, "fd", "1")
		if s, err = filepath.
			EvalSymlinks(procfd1); err != nil || s != os.DevNull {
			pids = append(pids, pid)
		}
	}
	err = nil
	sort.Reverse(sort.IntSlice(pids))
	procs := make([]*os.Process, len(pids))
	for i, pid := range pids {
		if procs[i], err = os.FindProcess(pid); err != nil {
			break
		}
	}
	return procs, err
}
