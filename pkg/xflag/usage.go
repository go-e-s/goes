// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xflag

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/template"
)

// These results are passed to the usage template execution.
var UsageData = func(flags *flag.FlagSet) any {
	return flags
}

// Each usage template includes these functions.
var UsageFuncs = template.FuncMap{
	"flags": SprintDefaults,
}

// Redirect [FlagSet.PrintDefaults] to string.
func SprintDefaults(flags *flag.FlagSet) string {
	save := flags.Output()
	defer flags.SetOutput(save)
	var sb strings.Builder
	flags.SetOutput(&sb)
	flags.PrintDefaults()
	return sb.String()
}

type UsageTextTemplate string

// Silently [flag.FlagSet.Parse] args.
// If the returned error is [flag.ErrHelp],
// create a [text/template] with [UsageFuncs]
// then parse and execute
// to [flag.FlagSet.Output] with [UsageData].
func (utt UsageTextTemplate) Parse(flags *flag.FlagSet, args []string) error {
	w := flags.Output()
	name := flags.Name()
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	flags.Init(name, flag.ContinueOnError)
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		tmpl := strings.TrimLeft(string(utt), " \t\n")
		tt, terr := template.New("usage").Funcs(UsageFuncs).Parse(tmpl)
		if terr == nil {
			terr = tt.Execute(w, UsageData(flags))
		}
		if terr != nil {
			name = strings.Replace(name, " ", ":", -1)
			fmt.Fprint(w, name, ":usage:", err, "\n")
		}
	}
	return err
}

// [TemplateUsageIn] [flag.CommandLine]
func TemplateUsage(tmpl string) {
	TemplateUsageIn(flag.CommandLine, tmpl)
}

// Assign [FlagSet.Usage] to a closure that creates a new [text/template]
// with [UsageFuncs]; parses “tmpl”; then [text/template.Template.Execute]'s
// to [flag.FlagSet.Output] with [UsageData].
func TemplateUsageIn(flags *flag.FlagSet, tmpl string) {
	flags.Usage = func() {
		w := flags.Output()
		tmpl = strings.TrimLeft(tmpl, " \t\n")
		tt, err := template.New("usage").Funcs(UsageFuncs).Parse(tmpl)
		if err == nil {
			err = tt.Execute(w, UsageData(flags))
		}
		if err != nil {
			name := strings.Replace(flags.Name(), " ", ":", -1)
			fmt.Fprint(w, name, ":usage:", err, "\n")
		}
	}
}
