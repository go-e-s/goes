// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !term && !osascript && unix && !linux && !android

package prompt

import "golang.org/x/sys/unix"

const (
	getreq = unix.TIOCGETA
	setreq = unix.TIOCSETA
)
