// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package kill

import (
	"context"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xflag"
	"github.com/platinasystems/goes/v2/pkg/xtext"
)

var Usage xflag.UsageTextTemplate = `
usage: {{.Name}} [flags] <pid>...
Signal process.

{{flags .}}`

var Signals = sync.OnceValue(func() []string {
	signals := make([]string, len(SignalNamed))
	for i, s := range SortedNames() {
		signals[i] = fmt.Sprintf("%2d) %s", SignalNamed[s], s)
	}
	return signals
})

var SortedNames = sync.OnceValue(func() []string {
	return slices.SortedFunc(maps.Keys(SignalNamed),
		func(i, j string) int {
			return int(SignalNamed[i]) - int(SignalNamed[j])
		})
})

func Kill(ctx context.Context, args []string) error {
	var (
		sig = DefaultSignal
		ok,
		kill_l bool
		kill_n = int(DefaultSignal)
		kill_s = DefaultSignalName
	)

	flags := flag.NewFlagSet("kill", flag.ContinueOnError)
	flags.SetOutput(xcontext.Value(ctx, &os.Stderr))

	err := xflag.Labels{
		{"l", "List signal names.", &kill_l},
		{"n", "Signal number.", &kill_n},
		{"s", "Signal name.", &kill_s},
	}.DefineIn(flags)
	if err != nil {
		return err
	}
	if err = Usage.Parse(flags, args); err != nil {
		return err
	} else {
		args = flags.Args()
	}
	if kill_l {
		pgsz := xtext.GetPageSize(os.Stdout)
		fmt.Print(xtext.TopDownLeftRight{pgsz, Signals()})
		return nil
	}
	if kill_n != int(DefaultSignal) {
		sig = Signal(kill_n)
	} else if kill_s != DefaultSignalName {
		if sig, ok = SignalNamed[strings.ToLower(kill_s)]; !ok {
			return xerrors.Invalid(kill_s)
		}
	}
	if len(args) == 0 {
		return xerrors.Incomplete("pid")
	}
	for _, arg := range args {
		if pid, err := strconv.ParseInt(arg, 10, 0); err != nil {
			return err
		} else if proc, err := os.FindProcess(int(pid)); err != nil {
			return err
		} else if err = proc.Signal(sig); err != nil {
			return err
		}
	}
	return nil
}
