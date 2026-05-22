// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xstrings

// Skip leading bytes from string.
func Skip(s string, n int) string {
	b := []byte(s)
	b = b[n:]
	return string(b)
}

// Truncate trailing bytes from string.
func Trunc(s string, n int) string {
	ns := len(s)
	if n >= ns {
		return ""
	}
	b := []byte(s)
	b = b[:ns-n]
	return string(b)
}

// Index of rune w/in string that isn't preceded by backslash.
func UnescapedRuneIndex(s string, q rune) int {
	var escaped bool
	for i, r := range s {
		if r == '\\' {
			escaped = true
			continue
		}
		if r == q {
			if !escaped {
				return i
			}
		}
		escaped = false
	}
	return -1
}
