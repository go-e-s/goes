// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !termios && !osascript && (term || windows || plan9)

package prompt

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

// [golang.org/x/term.ReadPassword] hidden input;
// otherwise, scan echoed input.
func Input(hidden bool, prompt string) ([]byte, error) {
	fmt.Print(prompt, ": ")
	defer fmt.Println()
	if hidden {
		return term.ReadPassword(int(os.Stdin.Fd()))
	}
	return gets()
}
