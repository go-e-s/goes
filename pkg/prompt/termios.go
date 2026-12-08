// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !term && !osascript && ((termios && (darwin || ios)) || (unix && !darwin && !ios))

package prompt

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Toggle echo with [golang.org/x/sys/unix.IoctlGetTermios]/IoctlSetTermios
// before and after scanning hidden input;
// otherwise, scan echoed input.
func Input(hidden bool, prompt string) ([]byte, error) {
	fmt.Print(prompt, ": ")
	defer fmt.Println()
	if hidden {
		modStdin(disableEcho)
		defer modStdin(enableEcho)
	}
	return gets()
}

func disableEcho(termios *unix.Termios) {
	termios.Lflag &^= unix.ECHO
}

func enableEcho(termios *unix.Termios) {
	termios.Lflag |= unix.ECHO
}

func modStdin(mod func(*unix.Termios)) error {
	fd := int(os.Stdin.Fd())
	termios, err := unix.IoctlGetTermios(fd, getreq)
	if err == nil {
		mod(termios)
		err = unix.IoctlSetTermios(fd, setreq, termios)
	}
	return err
}
