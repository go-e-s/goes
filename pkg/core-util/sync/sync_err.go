// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix && !(android || linux)

package sync

import "golang.org/x/sys/unix"

var Sync = unix.Sync
