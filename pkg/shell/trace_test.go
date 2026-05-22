// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"
	"testing"
)

//go:embed test-script.sh
//go:embed trace-script.txt
var traceFS embed.FS

func TestTrace(t *testing.T) {
	const testFN = "test-script.sh"
	verbose := testing.Verbose()
	w := t.Output()
	ctx := context.Background()

	testF, err := traceFS.Open(testFN)
	if err != nil {
		t.Fatal(err)
	}
	defer testF.Close()
	input := NewInputScript(testFN, testF)

	traceBuffer := new(bytes.Buffer)
	Trace.SetOutput(traceBuffer)

	for {
		stmt, err := input.Parse(ctx, "trace-test> ")
		if err != nil {
			if errors.Is(err, EOS) {
				break
			}
			fmt.Fprintln(w, err)
			t.FailNow()
		}
		Trace.Println(stmt)
	}

	traceScanner := bufio.NewScanner(traceBuffer)

	wantData, err := traceFS.ReadFile("trace-script.txt")
	if err != nil {
		t.Fatal(err)
	}
	wantLines := strings.Split(string(wantData), "\n")

	for i := 0; traceScanner.Scan(); i++ {
		got := traceScanner.Text()
		if i >= len(wantLines) || len(wantLines[i]) == 0 {
			fmt.Fprintln(w, "FAIL:", got)
			t.Fail()
			continue
		}
		want := wantLines[i]
		if got != want {
			fmt.Fprintln(w, "FAIL:", got)
			fmt.Fprintln(w, "WANT:", want)
			t.Fail()
		} else if verbose {
			fmt.Fprintln(w, "PASS:", got)
		}
	}
}
