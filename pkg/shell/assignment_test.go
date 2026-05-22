// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"fmt"
	"testing"
)

var AssignmentTests = []struct {
	arg,
	key,
	val string
	isAppend bool
}{
	{"foo=bar", "foo", "bar", false},
	{"foo=", "foo", "", false},
	{"foo+=bar", "foo", "bar", true},
	{"foo=( an array )", "foo", "( an array )", false},
}

func TestAssignment(t *testing.T) {
	for i, test := range AssignmentTests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			a, ok := MatchAssignment(test.arg)
			if !ok {
				t.Fatal("mismatch:", test.arg)
			}
			if key := a.Key(); key != test.key {
				t.Error(key, "!=", test.key)
			}
			if val := a.Value(); val != test.val {
				t.Error(val, "!=", test.val)
			}
			if v := a.IsAppend(); v != test.isAppend {
				t.Error(v, "!=", test.isAppend)
			}
		})
	}
}
