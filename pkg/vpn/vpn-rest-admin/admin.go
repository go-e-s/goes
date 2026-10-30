// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_admin

import (
	"bufio"
	"context"
	"encoding/pem"
	"fmt"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	vpn_rest_client "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-client"
	vpn_rest_path "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-path"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xpem"
)

var Features = goes.Features{
	"approve":     Approve,
	"certify":     Certify,
	"deny":        Deny,
	"get":         Get,
	"reload":      Reload,
	"subscribe":   Subscribe,
	"unsubscribe": Unsubscribe,
	"update":      Update,
}

func Approve(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "APPROVE"

	err := flagset.Parse(args[1:], `
usage: APPROVE [-flags] <registry-url> <subscriber> [zone]...
Approve pending subscription to the default, specified,
or with “*”, all zones.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	switch args = flagset.Args(); len(args) {
	case 0:
		return xerrors.Incomplete("registry-url")
	case 1:
		return xerrors.Incomplete("subscriber")
	}

	cl, err := vpn_rest_client.New(args[0])
	if err != nil {
		return err
	}

	p := vpn_rest_path.Append(vpn_rest_path.Approve, args[1])
	// FIXME zone(s)?
	_, err = cl.Put(ctx, os.Stdout, "", nil, p)
	return err
}

// Certify writes the peer certificate to [RegistryFile].
func Certify(ctx context.Context, args []string) error {
	var flags struct {
		Yes bool `flag:"y" usage:"To force write of remote certificate."`
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "CERTIFY"

	err := flagset.Parse(args[1:], `
usage: CERTIFY [-flags] <registry-url>
Import registry certificate.`, "\n\n", flagset)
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

	rsp, err := cl.Get(ctx, os.Stdout, vpn_rest_path.Certify)
	if err != nil {
		return err
	}
	if rsp.TLS == nil {
		return fmt.Errorf("%v: doesn't support TLS", args[0])
	}
	if len(rsp.TLS.PeerCertificates) == 0 {
		return fmt.Errorf("%v: no certificates", args[0])
	}

	r := bufio.NewReader(os.Stdin)
	w := os.Stdout

	for _, c := range rsp.TLS.PeerCertificates {
		if err = xpem.ExecuteTemplate(w, "cert", c); err != nil {
			return err
		}
	}

	fn := vpn_sec.ConfigFile()
	if !flags.Yes {
		fmt.Fprint(w, `Enter "yes" to append `, vpn_sec.Flags.PEM, ": ")
		s, err := r.ReadString('\n')
		if err != nil || strings.TrimSpace(s) != "yes" {
			return err
		}
	}

	return xpem.AppendFile(fn, &pem.Block{
		Type:  "CERTIFICATE",
		Bytes: rsp.TLS.PeerCertificates[0].Raw,
	})
}

func Deny(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "DENY"

	err := flagset.Parse(args[1:], `
usage: DENY [-flags] <registry-url> <subscriber>
Reject the named subscription.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	switch args = flagset.Args(); len(args) {
	case 0:
		return xerrors.Incomplete("registry-url")
	case 1:
		return xerrors.Incomplete("subscriber")
	}

	cl, err := vpn_rest_client.New(args[0])
	if err != nil {
		return err
	}

	p := vpn_rest_path.Append(vpn_rest_path.Deny, args[1])
	_, err = cl.Put(ctx, os.Stdout, "", nil, p)
	return err
}

func Get(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "GET"

	err := flagset.Parse(args[1:], `
usage: GET [-flags] <registry-url> <path>
Get or list registry file(s).
	`, "\n\n", flagset)
	if err != nil {
		return err
	}

	switch args = flagset.Args(); len(args) {
	case 0:
		return xerrors.Incomplete("registry-url")
	case 1:
		return xerrors.Incomplete("path")
	}

	cl, err := vpn_rest_client.New(args[0])
	if err != nil {
		return err
	}

	_, err = cl.Get(ctx, os.Stdout, args[1])
	return err
}

func Reload(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "RELOAD"

	err := flagset.Parse(args[1:], `
usage: RELOAD [-flags] <registry-url>
RESTful reload registry configuration.`, "\n\n", flagset)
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

	_, err = cl.Put(ctx, os.Stdout, "", nil, vpn_rest_path.Reload)
	return err
}

func Subscribe(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "SUBSCRIBE"

	err := flagset.Parse(args[1:], `
usage: SUBSCRIBE [-flags] <registry-url>
RESTful subscribe to VPN.`, "\n\n", flagset)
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

	_, err = cl.Put(ctx, os.Stdout, "", nil, vpn_rest_path.Subscribe)
	return err
}

func Unsubscribe(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "UNSUBSCRIBE"

	err := flagset.Parse(args[1:], `
usage: UNSUBSCRIBE [-flags] <registry-url> <subscriber>
Unsubscribe the named guest or exchange.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	switch args = flagset.Args(); len(args) {
	case 0:
		return xerrors.Incomplete("registry-url")
	case 1:
		return xerrors.Incomplete("subscriber")
	}

	cl, err := vpn_rest_client.New(args[0])
	if err != nil {
		return nil
	}

	p := vpn_rest_path.Append(vpn_rest_path.Unsubscribe, args[1])
	_, err = cl.Put(ctx, os.Stdout, "", nil, p)
	return err
}

func Update(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&vpn_sec.Flags)
	flagset.Label = "UPDATE"

	err := flagset.Parse(args[1:], `
usage: UPDATE [-flags] <registry-url>
Download and install program update from registry.`, "\n\n", flagset)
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

	if err = cl.VcsCheck(ctx); err == nil {
		fmt.Println(program.Path(), "is up to date.")
	}
	return err
}
