// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xcontext

import (
	"context"
	"fmt"
	"os"
)

func Stdin(ctx context.Context) *os.File  { return Value(ctx, &os.Stdin) }
func Stdout(ctx context.Context) *os.File { return Value(ctx, &os.Stdout) }
func Stderr(ctx context.Context) *os.File { return Value(ctx, &os.Stderr) }

func Print(ctx context.Context, args ...any) (int, error) {
	return fmt.Fprint(Stdout(ctx), args...)
}

func Printf(ctx context.Context, format string, args ...any) (int, error) {
	return fmt.Fprintf(Stdout(ctx), format, args...)
}

func Println(ctx context.Context, args ...any) (int, error) {
	return fmt.Fprintln(Stdout(ctx), args...)
}

func Printlns[T any](ctx context.Context, items []T) (int, error) {
	var n int
	stdout := Stdout(ctx)
	for _, item := range items {
		i, err := fmt.Fprintln(stdout, item)
		if err != nil {
			return n, err
		}
		n += i
	}
	return n, nil
}

func Errata(ctx context.Context, args ...any) (int, error) {
	return fmt.Fprint(Stderr(ctx), args...)
}

func Errataf(ctx context.Context, format string, args ...any) (int, error) {
	return fmt.Fprintf(Stderr(ctx), format, args...)
}

func Errataln(ctx context.Context, args ...any) (int, error) {
	return fmt.Fprintln(Stderr(ctx), args...)
}
