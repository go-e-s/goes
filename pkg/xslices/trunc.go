// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xslices

// Truncate last slice entry.
func Trunc[S ~[]E, E any](slice S) S {
	n := len(slice)
	if n > 0 {
		slice = slice[:n-1]
	}
	return slice
}
