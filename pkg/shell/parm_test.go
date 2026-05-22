// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"fmt"
	"testing"
)

var NamedParmTests = []struct {
	input, want, rem string
}{
	{"foo", "foo", ""},
	{"foo_bar", "foo_bar", ""},
	{"foo.bar", "foo", ".bar"},
	{"f00.bar", "f00", ".bar"},
	{"f.bar", "f", ".bar"},
	{"0.bar", "", "0.bar"},
}

var PositionalParmTests = []struct {
	input, want, rem string
}{
	{"0", "0", ""},
	{"0foo", "0", "foo"},
	{"10foo", "10", "foo"},
	{"foo", "", "foo"},
}

func TestParm(t *testing.T) {
	if testing.Verbose() {
		TestLog = t.Log
		TestLogf = t.Logf
	}
	t.Run("name", func(t *testing.T) {
		for i, test := range NamedParmTests {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				got, rem := ParmName(test.input)
				if got != test.want {
					t.Errorf("%q != %q", got, test.want)
				} else if rem != test.rem {
					t.Errorf("%q != %q", rem, test.rem)
				}
			})
		}
	})
	t.Run("position", func(t *testing.T) {
		for i, test := range PositionalParmTests {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				got, rem := ParmPosition(test.input)
				if got != test.want {
					t.Errorf("%q != %q", got, test.want)
				} else if rem != test.rem {
					t.Errorf("%q != %q", rem, test.rem)
				}
			})
		}
	})
}
