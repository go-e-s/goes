// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

var HeredocTests = []struct {
	arg,
	text,
	want string
	fd       int
	isquoted bool
}{
	{"<<EOF", `
hello world
EOF
`[1:], `
hello world
`[1:], 0, false},
	{"3<<EOF", `
hello world
EOF
`[1:], `
hello world
`[1:], 3, false},
	{"<<-EOF", `
	hello world
EOF
`[1:], `
hello world
`[1:], 0, false},
	{"3<<-EOF", `
	hello world
EOF
`[1:], `
hello world
`[1:], 3, false},
	{"<<\\EOF", `
hello ${USER}
EOF
`[1:], `
hello ${USER}
`[1:], 0, true},
	{"3<<-\\EOF", `
	hello ${USER}
EOF
`[1:], `
hello ${USER}
`[1:], 3, true},
}

func TestHeredoc(t *testing.T) {
	ctx := context.Background()
	for i, test := range HeredocTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			input := NewInputScript("heredoc-test",
				strings.NewReader(test.text))
			if hd, ok := MatchHeredoc(test.arg); !ok {
				t.Error("mismatch")
			} else if err := hd.Scan(ctx, input); err != nil {
				t.Error(err)
			} else if fd, err := hd.FD(); err != nil {
				t.Error(err)
			} else if fd != test.fd {
				t.Error("fd", fd, "!=", test.fd)
			} else if got := hd.Text(); got != test.want {
				t.Error(got)
			}
		})
	}
}
