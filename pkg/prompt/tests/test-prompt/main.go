// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/prompt"
)

func main() {
	prog := filepath.Base(os.Args[0])
	hidden := flag.Bool("n", false, "Don't echo input.")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(),
			"usage: %s [-flags] [prompt]...\n\n", prog)
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		args = []string{"Enter text"}
	}
	data, err := prompt.Input(*hidden, strings.Join(args, " "))
	if err != nil {
		fmt.Printf("%s: %v\n", prog, err)
		os.Exit(1)
	}
	fmt.Printf("You entered: %q\n", data)
}
