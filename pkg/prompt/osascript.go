// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !term && !termios && (osascript || darwin || ios)

package prompt

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Pop-up dialog with [os/exec.Command] executed osascript.
func Input(hidden bool, prompt string) ([]byte, error) {
	script := new(strings.Builder)
	script.WriteString(`display dialog "`)
	script.WriteString(strings.ReplaceAll(prompt, `"`, `\"`))
	script.WriteString(`" default answer "" `)
	if hidden {
		script.WriteString(`with hidden answer `)
	}
	script.WriteString(`with title "`)
	script.WriteString(filepath.Base(os.Args[0]))
	script.WriteString(`" buttons {"Cancel", "OK"} default button "OK"`)
	cmd := exec.Command("osascript", "-e", script.String())
	out, err := cmd.Output()
	if err == nil {
		const prefix = "text returned:"
		out = bytes.TrimSpace(out)
		if i := bytes.Index(out, []byte(prefix)); i > 0 {
			out = out[i+len(prefix):]
		}
	}
	return out, err
}
