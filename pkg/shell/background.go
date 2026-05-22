// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

var background struct {
	sync.Mutex
	cancel []context.CancelFunc
	desc   []string
}

func backgroundCancel(job int) error {
	background.Lock()
	defer background.Unlock()
	i := job - 1
	if 0 > i || i >= len(background.cancel) {
		return xerrors.Range(job)
	}
	if background.cancel[i] == nil {
		return fmt.Errorf("%d: already canceled", job)
	}
	background.cancel[i]()
	return nil
}

func backgroundContext(ctx context.Context, args []string) (
	context.Context, int,
) {
	desc := strings.Join(args, " ")
	ctx, cancel := context.WithCancel(ctx)
	background.Lock()
	background.cancel = append(background.cancel, cancel)
	background.desc = append(background.desc, desc)
	job := len(background.cancel)
	background.Unlock()
	fmt.Fprintf(os.Stderr, "[%d] + %s\n", job, desc)
	return ctx, job
}

// Delete 1-based job
func backgroundDone(job int, err error) {
	background.Lock()
	defer background.Unlock()
	if i, n := job-1, len(background.cancel); i < n {
		desc := background.desc[i]
		background.cancel[i] = nil
		background.desc[i] = ""
		if i == n-1 {
			background.cancel = background.cancel[:n-1]
			background.desc = background.desc[:n-1]
		}
		fmt.Fprintf(os.Stderr, "[%d] - %s\n", job, desc)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
}

func backgroundGo(
	ctx context.Context,
	args []string,
	f func(context.Context) error,
) {
	ctx, job := backgroundContext(ctx, args)
	WG.Go(func() {
		backgroundDone(job, f(ctx))
	})
}

// Print list of background jobs.
func backgroundJobs(w io.Writer) {
	background.Lock()
	defer background.Unlock()
	for i, desc := range background.desc {
		if len(desc) > 0 {
			fmt.Fprintf(w, "[%d] %s\n", i+1, desc)
		}
	}
}
