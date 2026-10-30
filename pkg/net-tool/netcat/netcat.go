// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package netcat

import (
	"context"
	"errors"
	"flag"
	"net"
	"os"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		ListenMode    bool   `flag:"l" usage:"Listen mode."`
		SourcePort    uint   `flag:"p" usage:"Source port."`
		UDP           bool   `flag:"u" usage:"UDP mode."`
		ZeroIO        bool   `flag:"z" usage:"Zero-I/O mode to scan ports without sending data."`
		Verbose       func() `flag:"v" usage:"Verbose mode."`
		Numeric       bool   `flag:"n" usage:"Numeric IPs only."`
		Timeout       uint   `flag:"w" usage:"Wait timeout in seconds."`
		KeepListening bool   `flag:"k" usage:"Keep listening."`
		Unix          bool   `flag:"U" usage:"Unix Domain Sockets."`
	}{
		Timeout: 30,
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "NETCAT"
	flagset.Struct(&flags)
	err := flagset.Parse(args[1:], `
usage: NETCAT <host> <port>
Pipe stdin/out with TCP connection to the named or numbered host/port.
`, flagset)
	if err != nil {
		return err
	}

	nw := "tcp"
	if flags.UDP {
		nw = "udp"
	}

	if flags.ListenMode {
		return xerrors.FIXME("listen")
	}

	if args = flag.Args(); len(args) == 0 {
		return xerrors.Incomplete("host")
	} else if len(args) == 1 {
		return xerrors.Incomplete("port")
	}

	var d *net.Dialer
	if flags.Numeric {
		d = new(net.Dialer)
	} else if rc, err := resolv_conf.New(); err != nil {
		return err
	} else {
		xdns.TLSConfig.InsecureSkipVerify = rc.Options.Bool["skip"]
		d = xdns.NewDialer(rc.Nameservers...)
		args[0] = rc.FQDN(args[0])[0]
	}

	d.Timeout = time.Duration(flags.Timeout) * time.Second

	address := net.JoinHostPort(args[0], args[1])
	conn, err := d.DialContext(ctx, nw, address)
	if err != nil {
		return err
	}
	defer conn.Close()

	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	wg.Go(func() {
		defer os.Stdin.Close()
		b := make([]byte, 4<<10)
		for {
			select {
			case <-ctx.Done():
				return
			default:
				dl := time.Now().Add(time.Second)
				err := conn.SetReadDeadline(dl)
				if err != nil {
					return
				}
				nr, err := conn.Read(b)
				if err == nil {
					nw, err := os.Stdout.Write(b[:nr])
					if err != nil || nw != nr {
						return
					}
				} else if !errors.
					Is(err, os.ErrDeadlineExceeded) {
					return
				}
			}
		}
	})
	b := make([]byte, 1514-14-20-20)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			nr, err := os.Stdin.Read(b)
			if err != nil {
				return err
			}
			nw, err := conn.Write(b[:nr])
			if err != nil {
				return err
			} else if nw != nr {
				return xerrors.Underrun("copy")
			}
		}
	}
	return nil
}
