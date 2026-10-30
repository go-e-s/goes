// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package www_echo

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xsync"
)

const DefaultListen = ":8080"

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "WWW-ECHO"
	err := flagset.Parse(args[1:], `
usage: WWW-ECHO [<address>][:<port>]
WWW echo server that responds with path of http request.
Default listen: `+DefaultListen)
	if err != nil {
		return err
	}

	args = flag.Args()

	a := DefaultListen
	if len(args) > 0 {
		a = args[0]
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Path[1:])
	})

	srv := &http.Server{Addr: a}
	cctx, cancel := context.WithCancel(ctx)

	var wg xsync.WaitGroup
	wg.Go(func() {
		const timeout = 10 * time.Second
		<-cctx.Done()
		goes.Verbose.Println("done")
		shutdownContext, shutdownCancel := context.
			WithTimeout(context.Background(), timeout)
		defer shutdownCancel()
		goes.Verbose.Println("shutdown...")
		srv.Shutdown(shutdownContext)
	})

	goes.Verbose.Println("start", a, "service")
	defer goes.Verbose.Println("stopped", a, "service")

	err = xerrors.Suppress(srv.ListenAndServe(), http.ErrServerClosed)
	cancel()
	wg.Wait()
	return err
}
