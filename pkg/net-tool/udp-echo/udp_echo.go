// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package udp_echo

import (
	"context"
	"net"
	"net/netip"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xsync"
)

func Feature(ctx context.Context, args []string) error {
	var udpa *net.UDPAddr

	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "UDP-ECHO"
	err := flagset.Parse(args[1:], `
usage: UDP-ECHO [[address]:port]
UDP echo server. (default listen: “:7”)`)
	if err != nil {
		return err
	}
	if args = flagset.Args(); len(args) == 0 {
		udpa = &net.UDPAddr{Port: 7}
	} else if ap, err := netip.ParseAddrPort(args[0]); err != nil {
		return err
	} else {
		udpa = net.UDPAddrFromAddrPort(ap)
	}

	c, err := net.ListenUDP("udp", udpa)
	if err != nil {
		return err
	}

	goes.Verbose.Println("start", udpa, "service")
	defer goes.Verbose.Println("stopped", udpa, "service")
	defer c.Close()

	var wg xsync.WaitGroup
	wg.Go(func() { udpEchoReply(ctx, c) })

	<-ctx.Done()
	wg.Wait()

	return nil
}

func udpEchoReply(ctx context.Context, c *net.UDPConn) {
	pg := make([]byte, 4<<10)
	for {
		n, from, err := c.ReadFromUDP(pg)
		if err != nil {
			if ctx.Err() != context.Canceled {
				goes.Errata.Println(err)
			}
			break
		}
		if _, err = c.WriteTo(pg[:n], from); err != nil {
			goes.Verbose.Println(err)
			break
		}
	}
}
