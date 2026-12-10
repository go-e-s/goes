// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package main

import (
	"fmt"

	"github.com/go-e-s/goes/v3/pkg/goes"
)

func main() {
	fmt.Printf("cache: %q\n", goes.Dir.Cache)
	fmt.Printf("config: %q\n", goes.Dir.Config)
	fmt.Printf("data: %q\n", goes.Dir.Data)
	fmt.Printf("run: %q\n", goes.Dir.Run)
	fmt.Printf("state: %q\n", goes.Dir.State)
}
