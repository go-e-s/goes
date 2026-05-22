// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xslices

// Return last slice entry or (ZERO, false) if empty.
func Tail[S ~[]E, E any](slice S) (E, bool) {
	n := len(slice)
	if n == 0 {
		var e E
		return e, false
	}
	return slice[n-1], true
}
