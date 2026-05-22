// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"strings"
)

// If set, evaluate [Global] PS# [Parm];
// otherwise, return:
// "> " for PS2+,
// "# " if root,
// or "$ ".
func PS(ctx context.Context, n int) string {
	psn := fmt.Sprint("PS", n)
	if parm, ok := Global[psn]; ok {
		sb := new(strings.Builder)
		for _, s := range parm.Strings() {
			x, err := Expand(ctx, nil, s, 0)
			if err != nil {
				break
			}
			for _, xs := range x {
				if sb.Len() > 0 {
					sb.WriteRune(' ')
				}
				sb.WriteString(xs)
			}
		}
		if sb.Len() > 0 {
			return sb.String()
		}
	}
	if n != 1 {
		return "> "
	}
	if CurrentUser.Uid == "0" {
		return "# "
	}
	return "$ "
}
