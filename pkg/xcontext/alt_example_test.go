// Copyright © 2023-2026 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the BSD-style license
// described in the golang/LICENSE file.

package xcontext

import (
	"context"
	"io"
	"os"
	"sync"
)

func ExampleWithAlt() {
	var wg sync.WaitGroup

	pr, pw, err := os.Pipe()
	if err != nil {
		panic(err)
	}

	ctx := context.Background()
	ctx = WithAlt(ctx, &os.Stdin, pr)
	ctx = WithAlt(ctx, &os.Stdout, pw)

	wg.Go(func() {
		w := Value(ctx, &os.Stdout)
		w.WriteString("hello world\n")
		w.Close()
	})

	io.Copy(os.Stdout, Value(ctx, &os.Stdin))
	wg.Wait()

	// Output:
	// hello world
}
