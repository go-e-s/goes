// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package goes

import (
	"fmt"
	"os"
	"path"
	"runtime"
)

type Printer struct {
	PF **os.File
	enabled,
	tracing bool
}

var (
	Errata = Printer{
		PF:      &os.Stderr,
		enabled: true,
		tracing: false,
	}
	Fault = Printer{
		PF:      &os.Stderr,
		enabled: true,
		tracing: true,
	}
	Info = Printer{
		PF:      &os.Stdout,
		enabled: true,
		tracing: false,
	}
	Trace = Printer{
		PF:      &os.Stdout,
		enabled: false,
		tracing: true,
	}
	Verbose = Printer{
		PF:      &os.Stdout,
		enabled: false,
		tracing: false,
	}
)

var PrinterFlags = struct {
	Quiet   func() `flag:"quiet" usage:"Suppress non-critical errors."`
	Trace   func() `flag:"trace" usage:"Enable debug output."`
	Verbose func() `flag:"verbose" usage:"Verbose output."`
}{
	Quiet: func() {
		Errata.Disable()
		Info.Disable()
	},
	Trace:   Trace.Enable,
	Verbose: Verbose.Enable,
}

// Noop if Fault.
func (p *Printer) Disable() {
	if p != &Fault {
		p.enabled = false
	}
}

func (p *Printer) Enable() {
	p.enabled = true
}

func (p *Printer) IsEnabled() bool {
	return p.enabled
}

func (p *Printer) Print(args ...any) (n int, err error) {
	if p.enabled {
		n, err = p.out(func(b []byte) []byte {
			return fmt.Appendln(b, args...)
		})
	}
	return
}

func (p *Printer) Printf(format string, args ...any) (n int, err error) {
	if p.enabled {
		n, err = p.out(func(b []byte) []byte {
			return fmt.Appendf(b, format, args...)
		})
	}
	return
}

func (p *Printer) Println(args ...any) (n int, err error) {
	if p.enabled {
		n, err = p.out(func(b []byte) []byte {
			return fmt.Appendln(b, args...)
		})
	}
	return
}

// Noop if Fault.
func (p *Printer) Toggle() {
	if p != &Fault {
		p.enabled = !p.enabled
	}
}

func (p *Printer) out(f func([]byte) []byte) (int, error) {
	b := make([]byte, 0, 4096)
	if p.tracing {
		if _, file, line, ok := runtime.Caller(2); ok {
			b = fmt.Append(b, path.Base(file), ":", line, ": ")
		} else {
			b = append(b, "???:0: "...)
		}
	}
	return (*p.PF).Write(f(b))
}
