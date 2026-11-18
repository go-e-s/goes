// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Package goes provides a GO-Embedded-System where the importing main program
// defines its [Features] before calling [Features.Main], e.g.
//
//	var feature = goes.Features{
//		"hello": show.Value{"hello"}.Feature,
//	}.
//
//	func main() { goes.Perform(feature.Select) }
//
// Or perform a single feature,
//
//	func main() { goes.Perform(echo.Feature) }

package goes

import (
	"context"
	"flag"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xmaps"
	"github.com/platinasystems/goes/v2/pkg/xos"
)

// Each feature returns [xerrors.Usage] and [xerrors.Completions]
// if args[1] is "-h" or "-complete" respectively.
type Feature = func(context.Context, []string) error
type Features map[string]Feature

var closers []io.Closer
var wg sync.WaitGroup

func Go(f func()) { wg.Go(f) }

// Perform [Feature] with [os.Args] in an interruptible
// [context.Context] and process any errors with [xerrors.Egress].
func Perform(feature Feature) {
	ctx := context.Background()
	ctx, stop := signal.NotifyContext(ctx, xos.Termination...)
	defer stop()

	args := slices.Clone(os.Args)
	args[0] = filepath.Base(args[0])
	err := feature(ctx, args)
	for _, v := range closers {
		v.Close()
	}
	wg.Wait()
	xerrors.Egress(err)
}

func (m Features) Complete(ctx context.Context, args []string) []string {
	if len(args) == 0 {
		return m.keys()
	}
	feature, ok := m[args[0]]
	if !ok {
		return complete.Glossary(m.keys(), args[0])
	}
	if c, ok := feature(ctx, args).(xerrors.Completions); ok {
		return c
	}
	return nil
}

func (m Features) IsBuiltIn(k string) bool {
	_, ok := m[k]
	return ok
}

func (m Features) Select(ctx context.Context, args []string) error {
	flagset := NewFlagSet(args[0])
	flagset.CompleteFlag = func(f *flag.Flag, s string) []string {
		return complete.File(s)
	}
	flagset.CompleteParm = func(parms []string) []string {
		return m.Complete(ctx, parms)
	}
	flagset.Label = "SELECT"
	err := flagset.Parse(args[1:], `
usage: SELECT [-flags] <feature> [args]
Perform feature.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	if args = flagset.Args(); len(args) == 0 {
		return xerrors.Incomplete("feature")
	}
	if feature, ok := m[args[0]]; !ok {
		err = xerrors.NotFound(args[0])
	} else if err = feature(ctx, args); err != nil &&
		!xerrors.IsUsage(err) &&
		!xerrors.IsCompletions(err) &&
		!xerrors.IsMarked(err) {
		err = xerrors.Label(err, args[0])
	}
	return err
}

func (m Features) keys() []string {
	keys := xmaps.Keys(m)
	slices.Sort(keys)
	return keys
}
