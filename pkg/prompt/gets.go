// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !osascript

package prompt

import (
	"bufio"
	"os"
)

func gets() ([]byte, error) {
	sc := bufio.NewScanner(os.Stdin)
	if sc.Scan() {
		return sc.Bytes(), nil
	}
	return nil, sc.Err()
}
