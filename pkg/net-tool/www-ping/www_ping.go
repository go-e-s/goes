// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package www_ping

import (
	"context"
	"crypto/tls"
	"flag"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

const DefaultURL = "http://localhost/hello:8080"

func Feature(ctx context.Context, args []string) error {
	const nl = "\n"

	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "WWW-PING"
	err := flagset.Parse(args[1:], `
usage: WWW-PING [url]
Ping WWW echo server.

Default url: `+DefaultURL)
	if err != nil {
		return err
	}

	args = flag.Args()

	req := DefaultURL
	if len(args) > 0 {
		req = args[0]
		if !strings.HasPrefix(req, "http") {
			xerrors.Invalid(req)
		}
	}

	rc, err := resolv_conf.New()
	if err != nil {
		return err
	}

	tp := http.DefaultTransport.(*http.Transport).Clone()
	tp.DialContext = xdns.NewDialer(rc.Nameservers...).DialContext

	if strings.HasPrefix(req, "https") {
		rootcas, err := xdns.RootCAs()
		if err != nil {
			return err
		}
		tp.TLSClientConfig = &tls.Config{
			MinVersion:         tls.VersionTLS13,
			RootCAs:            rootcas,
			InsecureSkipVerify: rc.Options.Bool["skip"],
		}
	}

	cl := &http.Client{
		Transport: tp,
	}

	resp, err := cl.Get(req)
	if err == nil {
		defer resp.Body.Close()
		io.Copy(os.Stdout, resp.Body)
		os.Stdout.WriteString(nl)
	}
	return err
}
