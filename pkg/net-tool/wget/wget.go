// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2015-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package wget

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		Base   string `flag:"B" usage:"Base URL to resolve '../' prefaced relative links."`
		Input  string `flag:"i" usage:"Input file of URLs or stdin if '-'."`
		Output string `flag:"O" usage:"Cat downloads to file, or stdout if '-'.`
		Dir    string `flag:"P" usage:"Directory downloaded files."`
	}{
		Dir: ".",
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "WGET"
	err := flagset.Parse(args[1:], `
usage: WGET [-flags] <url>...
A non-interactive network downloader.

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	var urls []string
	if len(flags.Input) == 0 {
		urls = args
	} else {
		var r io.Reader = os.Stdin
		if flags.Input != "-" {
			if f, err := os.Open(flags.Input); err != nil {
				return err
			} else {
				defer f.Close()
				r = f
			}
		}
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			s := strings.TrimSpace(sc.Text())
			urls = append(urls, s)
		}
	}
	if len(urls) == 0 {
		return xerrors.Incomplete("URL(s)")
	}

	if len(flags.Base) > 0 {
		for i, s := range urls {
			if strings.HasPrefix(s, "../") {
				urls[i] = strings.
					Replace(s, "../", flags.Base, 1)
			}
		}
	}

	rc, err := resolv_conf.New()
	if err != nil {
		return err
	}

	tp := http.DefaultTransport.(*http.Transport).Clone()
	tp.DialContext = xdns.NewDialer(rc.Nameservers...).DialContext

	rootcas, err := xdns.RootCAs()
	if err != nil {
		return err
	}

	tp.TLSClientConfig = &tls.Config{
		MinVersion:         tls.VersionTLS13,
		RootCAs:            rootcas,
		InsecureSkipVerify: rc.Options.Bool["skip"],
	}

	cl := &http.Client{
		Transport: tp,
	}

	var w io.Writer
	if len(flags.Output) == 0 {
	} else if flags.Output == "-" {
		w = os.Stdout
	} else if f, err := os.Create(flags.Output); err == nil {
		defer f.Close()
		w = f
	}

	for _, s := range urls {
		var f *os.File
		u, err := url.Parse(s)
		if err != nil {
			return err
		}
		if w == nil {
			fn := filepath.Join(flags.Dir, path.Base(u.Path))
			f, err = os.Create(fn)
			if err != nil {
				return err
			}
			w = f
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			u.String(), http.NoBody)
		if err != nil {
			return err
		}
		rsp, err := cl.Do(req)
		if err != nil {
			return err
		}
		if rsp == nil {
			return xerrors.Invalid("response")
		}
		_, err = io.Copy(w, rsp.Body)
		rsp.Body.Close()
		if f != nil {
			f.Close()
			w = nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}
