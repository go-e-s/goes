// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"fmt"
	"testing"
)

var RedirTests = []struct {
	arg,
	op,
	word string
	fd int
}{
	{"</dev/null", "<", "/dev/null", 0},
	{">/dev/null", ">", "/dev/null", 1},
	{">>/dev/null", ">>", "/dev/null", 1},
	{"3<&0", "<&", "0", 3},
	{"3<&", "<&", "0", 3},
	{"3>&1", ">&", "1", 3},
	{"3>&", ">&", "1", 3},
	{"3<&-", "<&", "-", 3},
	{">|foo", ">|", "foo", 1},
	{">>|foo", ">>|", "foo", 1},
	{"2>>|foo", ">>|", "foo", 2},
}

func TestRedir(t *testing.T) {
	for i, test := range RedirTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if rd, ok := MatchRedir(test.arg); !ok {
				t.Error("mismatch")
			} else if op := rd.Op(); op != test.op {
				t.Error(op, "!=", test.op)
			} else if word := rd.Word(); word != test.word {
				t.Error(word, "!=", test.word)
			} else if fd, err := rd.SubjectFD(); err != nil {
				t.Error(err)
			} else if fd != test.fd {
				t.Error(fd, "!=", test.fd)
			}
		})
	}
}
