// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_show

import (
	"context"
	"os"

	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_rest_client "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-client"
	vpn_rest_path "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-path"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Show string

var Features = goes.Features{
	"address":   Show(vpn_rest_path.ShowAddress).Show,
	"admins":    Show(vpn_rest_path.ShowAdmins).Show,
	"domain":    Show(vpn_rest_path.ShowDomain).Show,
	"exchanges": Show(vpn_rest_path.ShowExchanges).Show,
	"pending":   Show(vpn_rest_path.ShowPending).Show,
	"prefix":    Show(vpn_rest_path.ShowPrefix).Show,
	"start":     Show(vpn_rest_path.ShowStart).Show,
	"status":    Show(vpn_rest_path.ShowStatus).Show,
	"registry": goes.Features{
		"vcs": Show(vpn_rest_path.ShowRegistryVersion).Show,
	}.Select,
	"subscriber": goes.Features{
		"addressed": Show(vpn_rest_path.ShowSubscriberAddressed).Show,
		"id":        Show(vpn_rest_path.ShowSubscriberId).Show,
		"named":     Show(vpn_rest_path.ShowSubscriberNamed).Show,
	}.Select,
	"subscribers": goes.Features{
		"all":      Show(vpn_rest_path.ShowSubscribersAll).Show,
		"in":       Show(vpn_rest_path.ShowSubscribersIn).Show,
		"matching": Show(vpn_rest_path.ShowSubscribersMatching).Show,
		"on":       Show(vpn_rest_path.ShowSubscribersOn).Show,
	}.Select,
}

func (show Show) Show(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "SHOW"

	err := flagset.Parse(args[1:], `
usage: SHOW [-flags] <registry-url> [arg]
RESTful query and print registry object.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	switch args = flagset.Args(); len(args) {
	case 0:
		return xerrors.Incomplete("registry-url")
	}

	cl, err := vpn_rest_client.New(args[0])
	if err != nil {
		return err
	}

	p := string(show)
	if len(args) > 1 {
		p = vpn_rest_path.Append(p, args[1:]...)
	}
	_, err = cl.Get(ctx, os.Stdout, p)
	return err
}
