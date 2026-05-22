// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

var TokenParserTests = []struct {
	input string
	want  []string
	more  bool
}{
	{input: `# comment`},
	{`echo hello world`, []string{"echo", "hello", "world"}, false},
	{`echo hello\ world`, []string{"echo", `hello\ world`}, false},
	{`echo hello ''`, []string{"echo", "hello", "''"}, false},
	{`echo 'hello world'`, []string{"echo", `'hello world'`}, false},
	{`echo "hello world"`, []string{"echo", `"hello world"`}, false},
	{`echo 'hello' "world"`, []string{"echo", `'hello'`, `"world"`}, false},
	{`echo h; echo w`, []string{"echo", "h", ";", "echo", "w"}, false},
	{`echo h && echo w`, []string{"echo", "h", "&&", "echo", "w"}, false},
	{`false || true`, []string{"false", "||", "true"}, false},
	{"msg=`echo hello world`", []string{"msg=`echo hello world`"}, false},
	{`msg=$(echo hello world)`, []string{`msg=$(echo hello world)`}, false},
	{`echo ${USER}`, []string{"echo", "${USER}"}, false},
	{`echo $((1 + 2))`, []string{"echo", "$((1 + 2))"}, false},
	{`echo $((1 + 2)):x`, []string{"echo", "$((1 + 2)):x"}, false},
	{`echo x:$((1 + 2))`, []string{"echo", "x:$((1 + 2))"}, false},
	{`hello() {echo hi}`, strings.Fields(`hello () { echo hi }`), false},
	{`hello() { echo hi }`, strings.Fields(`hello () { echo hi }`), false},
	{`hello () {echo hi}`, strings.Fields(`hello () { echo hi }`), false},
	{`hello () { echo hi }`, strings.Fields(`hello () { echo hi }`), false},
	{` cat <<EOF`, []string{"cat", "<<EOF"}, false},
	{`echo hello | wc`, []string{"echo", "hello", "|", "wc"}, false},
	{`echo hello|wc`, []string{"echo", "hello", "|", "wc"}, false},
	{`echo hello world |`, []string{"echo", "hello", "world", "|"}, true},
}

func TestTokens(t *testing.T) {
	var tp TokenParser
	verbose := testing.Verbose()
	if verbose {
		TestLog = t.Log
		TestLogf = t.Logf
	}
	w := t.Output()
	for i, test := range TokenParserTests {
		var gotMore, wantMore string
		tp.Reset()
		more := tp.Parse(test.input)
		if more {
			gotMore = "..."
		}
		if test.more {
			wantMore = "..."
		}
		if more != test.more ||
			slices.Compare(tp.Tokens, test.want) != 0 {
			fmt.Fprintf(w, "%3d:FAIL: %q%s != %q%s\n", i,
				tp.Tokens, gotMore, test.want, wantMore)
			t.Fail()
		} else if verbose {
			fmt.Fprintf(w, "%3d:PASS: %q%s\n", i, tp.Tokens, gotMore)
		}
	}
}
