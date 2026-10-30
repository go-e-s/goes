// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xerrors

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type ExitCoder interface {
	ExitCode() int
}

// Processes any error as follows.
//   - [Suppress] [context.Canceled], [io.EOF] and [net.ErrClosed]
//   - print [ErrUsage] to [os.Stderr] and return
//   - print [ErrCompletions] to [os.Stdout] and return
//   - Preface any other error with program name and print
//     to [os.Stderr]; then [os.Exit] if an [ExitError],
//     [ExitCoder], or an [exec.ExitError].
func Egress(err error) {
	err = Suppress(err, context.Canceled, io.EOF, net.ErrClosed)
	if err == nil {
		return
	}
	es := err.Error()
	if !strings.HasSuffix(es, "\n") {
		es += "\n"
	}
	if IsUsage(err) {
		os.Stderr.WriteString(es)
		return
	}
	if IsCompletions(err) {
		os.Stdout.WriteString(es)
		return
	}
	if !IsMarked(err) {
		w := new(strings.Builder)
		fmt.Fprint(w, filepath.Base(os.Args[0]), ":")
		colon := strings.IndexRune(es, ':')
		space := strings.IndexRune(es, ' ')
		if colon < 0 || (space > 0 && space < colon) {
			w.WriteRune(' ')
		}
		w.WriteString(es)
		es = w.String()
	}
	ecode, xe := UnwrappedExitError(err)
	if xe != nil {
		es = xe.Error()
	} else if xc, ok := UnwrappedExitCode(err); ok {
		ecode = xc
		es = ""
	} else {
		if ecer, ok := err.(ExitCoder); ok {
			ecode = ecer.ExitCode()
		} else {
			ecode = 1
		}
		if ee, ok := err.(*exec.ExitError); ok {
			if len(ee.Stderr) == 0 {
				es = ""
			} else {
				es = string(ee.Stderr)
			}
		}
	}
	if len(es) > 0 {
		if !strings.HasSuffix(es, "\n") {
			es += "\n"
		}
		os.Stderr.WriteString(es)
	}
	if ecode != 0 {
		os.Exit(ecode)
	}
}
