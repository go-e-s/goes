// Copyright © 2024-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package ncz

import (
	"context"
	"fmt"
	"os"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsdb"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
	"github.com/platinasystems/goes/v2/pkg/xsync"
)

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		CheckMode    string `flag:"C" usage:"Check mode: fail, or ignore."`
		DumpZone     bool   `flag:"D" usage:"Dump zone file in canonical format."`
		OutputFormat string `flag:"F" usage:"Output format: text, raw, or raw=N."`
		SN           string `flag:"L" usage:"Set source serial value."`
		SRVCheck     string `flag:"S" usage:"SRV record check: fail, warn, or ignore."`
		SPFCheck     string `flag:"T" usage:"SPF record check: fail, warn, or ignore."`
		NonTerminal  string `usage:"Non-terminal action: warn or ignore."`

		Class xdnsmessage.Class `flag:"c" usage:"Zone class."`

		Debug       bool   `flag:"d" usage:"Enable debugging."`
		ZoneFormat  string `flag:"f" usage:"Zone file format: text, or raw."`
		Integrity   string `flag:"i" usage:"Post-load zone integrity checks: full, full-sibling, local, local-sibling, or none."`
		FailureMode string `flag:"k" usage:"Failure mode: fail, warn, or ignore."`
		MaxTTL      uint   `flag:"l" usage:"Maximum permissible TTL (0 is no max)"`
		MXCheck     string `flag:"m" usage:"MX record check: fail, warn, or ignore."`
		NSCheck     string `flag:"n" usage:"If NS records are addresses: fail, warn, or ignore."`
		Output      string `flag:"o" usage:"Write to named file or standard output if (-)."`
		SecCheck    string `flag:"r" usage:"DNSSEC check: fail, warn, or ignore."`
		Style       string `flag:"s" usage:"Style: full or relative."`
		Chroot      string `flag:"t" usage:"Chroot directory."`
		Version     bool   `flag:"v" usage:"Print version then exit."`
		Root        string `flag:"w" usage:"Root dir of relative includes."`
	}{
		CheckMode:    "fail",
		OutputFormat: "text",
		SRVCheck:     "warn",
		SPFCheck:     "warn",
		NonTerminal:  "warn",
		Class:        xdnsmessage.ClassINET,
		ZoneFormat:   "text",
		Integrity:    "full",
		FailureMode:  "warn",
		MXCheck:      "warn",
		NSCheck:      "warn",
		Output:       "-",
		SecCheck:     "warn",
		Style:        "full",
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)

	flagset.Label = "NAMED-CHECKZONE"
	err := flagset.Parse(args[1:], `
usage: NAMED-CHECKZONE [-flags] {zone} {file | -}
Mimic BIND9's config verification tool.

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	if flags.Version {
		if s, err := program.MainVersion(); err != nil {
			return err
		} else {
			fmt.Println(s)
			return nil
		}
		return nil
	}

	var wg xsync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		wg.Wait()
	}()

	switch len(args) {
	case 0:
		return xerrors.Incomplete("zone")
	case 1:
		return xerrors.Incomplete("file")
	}

	zone, fn := args[0], args[1]

	wg.Go(func() { xdnsdb.Server(ctx) })

	if err = xdnsdb.Include(ctx, zone, fn); err != nil {
		return err
	}

	xdnsdb.Dump(os.Stdout)
	return nil
}
