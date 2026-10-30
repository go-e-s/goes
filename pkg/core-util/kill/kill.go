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

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/daemons"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xmaps"
	"github.com/platinasystems/goes/v2/pkg/xtext"
)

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

func Feature(ctx context.Context, args []string) error {
	var sig = DefaultSignal
	var ok bool
	flags := struct {
		Daemons bool   `flag:"d" usage:"Signal related daemons."`
		List    bool   `flag:"l" usage:"List signal names."`
		Number  uint   `flag:"n" usage:"Signal number."`
		Name    string `flag:"s" usage:"Signal name."`
	}{
		Number: uint(DefaultSignal),
		Name:   DefaultSignalName,
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.CompleteFlag = func(f *flag.Flag, arg string) []string {
		switch f.Name {
		case "s":
			names := xmaps.Keys(SignalNamed)
			return complete.Glossary(names, arg)
		}
		return nil
	}
	flagset.Label = "KILL"
	err := flagset.Parse(args[1:], `
usage: KILl [-flags] <pid>...
Signal process.

`, flagset)
	if err != nil {
		return err
	}

	if flags.List {
		pgsz := xtext.GetPageSize(os.Stdout)
		fmt.Print(xtext.TopDownLeftRight{pgsz, Signals()})
		return nil
	}
	if flags.Number != uint(DefaultSignal) {
		sig = Signal(flags.Number)
	} else if flags.Name != DefaultSignalName {
		if sig, ok = SignalNamed[strings.ToLower(flags.Name)]; !ok {
			return xerrors.Invalid(flags.Name)
		}
	}
	if flags.Daemons {
		return daemons.DoAll(ctx, func(proc *os.Process) error {
			return proc.Signal(sig)
		})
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
