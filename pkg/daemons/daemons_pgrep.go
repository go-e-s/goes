// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build darwin || ios || freebsd || openbsd

package daemons

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

// PIDs with matching process basename and no associated tty.
func List(ctx context.Context) ([]*os.Process, error) {
	thisPid := os.Getpid()

	pids, err := pgrep(ctx, "-t", "-", "-x", filepath.Base(program.Path()))
	if err != nil {
		return nil, xerrors.Label(err, "pgrep")
	}
	if len(pids) == 0 {
		return nil, nil
	}
	procs := make([]*os.Process, 0, len(pids))
	for _, pid := range pids {
		if pid != thisPid {
			if proc, e := os.FindProcess(pid); e == nil {
				procs = append(procs, proc)
			}
		}
	}
	return procs, nil
}

func pgrep(ctx context.Context, args ...string) ([]int, error) {
	output, err := exec.CommandContext(ctx, "pgrep", args...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			if ee.ProcessState.ExitCode() == 1 {
				err = nil
			}
		}
		return nil, err
	}
	var pids []int
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		var pid int
		line := scanner.Text()
		if _, err = fmt.Sscan(line, &pid); err != nil {
			break
		}
		pids = append(pids, pid)
	}
	return pids, err
}
