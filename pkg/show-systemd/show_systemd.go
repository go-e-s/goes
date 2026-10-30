// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package show_systemd

import (
	"context"
	"fmt"
	"html/template"
	"io"
	"os"
	"strconv"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xos"
)

const TextTemplate = `
[Unit]
Description={{.Description}}
After={{.After}}
Wants={{.Wants}}

[Service]
Type=simple
ExecStart={{.Program}}{{range .Args}} {{.}}{{end}}
KillMode=control-group
StandardInput={{.StdIn}}
StandardOutput={{.StdOut}}
StandardError={{.StdErr}}
Restart=on-success
RestartPreventExitStatus=1
SuccessExitStatus=TEMPFAIL SIGKILL SIGTERM

[Install]
WantedBy={{.WantedBy}}
`

func Feature(ctx context.Context, args []string) error {
	var m os.FileMode = 0664
	data := struct {
		Program     string
		Description string `flag:"description" usage:" "`
		After       string `flag:"after" usage:" "`
		Wants       string `flag:"wants" usage:" "`
		StdIn       string `flag:"stdin" usage:" "`
		StdOut      string `flag:"stdout" usage:" "`
		StdErr      string `flag:"stderr" usage:" "`
		WantedBy    string `flag:"wanted-by" usage:" "`
		Output      string `flag:"o" usage:"Writes config to named file or standard output if '-'."`

		Mode func(string) error `flag:"m" usage:"Octal permission bits. (default 0664)"`

		Args []string
	}{
		Program: program.Path(),
		Description: fmt.Sprint(program.MainPackageName(),
			" service"),
		After:    "network-online.target",
		Wants:    "network-online.target",
		StdIn:    "null",
		StdOut:   "journal",
		StdErr:   "inherit",
		WantedBy: "multi-user.target",
		Mode: func(s string) error {
			u, err := strconv.ParseUint(s, 8, 32)
			if err != nil {
				return xerrors.Label(err, "m")
			}
			m = os.FileMode(u)
			return nil
		},
		Output: "-",
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&data)
	flagset.Label = "SYSTEMD"
	err := flagset.Parse(args[1:], `
usage: SYSTEMD [flags] [args...]
Generate systemd config for program's named service.

`, flagset)
	if err != nil {
		return err
	}

	data.Args = flagset.Args()

	var w io.Writer
	if data.Output == "-" {
		w = os.Stdout
	} else if f, err := xos.TruncFile(data.Output, m); err != nil {
		return err
	} else {
		defer f.Close()
		w = f
	}

	tt, err := template.New("systemd").Parse(TextTemplate[1:])
	if err != nil {
		return err
	}

	return tt.Execute(w, data)
}
