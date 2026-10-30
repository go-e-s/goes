// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package echo

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/platinasystems/goes/v2/pkg/goes"
)

func Feature(ctx context.Context, args []string) error {
	var flags struct {
		Esc  bool `flag:"e" usage:"Interpret escapes."`
		NoNL bool `flag:"n" usage:"Print without trailing newline."`
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "ECHO"
	err := flagset.Parse(args[1:], `
usage: ECHO [-flags] [message]
Print message to stdout.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	args = flagset.Args()

	for i, arg := range args {
		if i > 0 {
			fmt.Print(" ")
		}
		if flags.Esc {
			text := []byte(fmt.Sprintf(`"%s"`, arg))
			err = json.Unmarshal(text, &arg)
			if err != nil {
				break
			}
		}
		fmt.Print(arg)
	}
	if !flags.NoNL {
		fmt.Println()
	}
	return err
}
