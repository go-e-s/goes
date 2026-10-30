// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package udp_ping

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
)

const (
	DefaultPort     = 7
	PacketWindow    = 4
	ExpectedPackets = 1024
)

func Feature(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "UDP-ECHO-SERVER"
	err := flagset.Parse(args[1:], `
usage: UDP-PING [[host] [interface]]
Ping host with sequenced packets.

Host:

  - [<ip6>]:<port>
  - <ip6>
  - <ip4>:<port>
  - <ip4>
  - <name>:<port>
  - <name>

Default: 127.0.0.1:7`)
	if err != nil {
		return err
	}

	args = flagset.Args()

	rc, err := resolv_conf.New()
	if err != nil {
		return err
	}
	xdns.TLSConfig.InsecureSkipVerify = rc.Options.Bool["skip"]

	d := xdns.NewDialer(rc.Nameservers...)

	host := fmt.Sprint("127.0.0.1:", DefaultPort)
	if len(args) > 0 {
		host = args[0]
	}

	rhs, rps, err := net.SplitHostPort(host)
	if err != nil {
		rhs = host
		rps = fmt.Sprint(DefaultPort)
	}
	ra, err := netip.ParseAddr(rhs)
	if err != nil {
		ras, err := d.Resolver.LookupNetIP(ctx, "ip", rhs)
		if err != nil {
			return err
		}
		ra = ras[0]
	}
	rp64, err := strconv.ParseUint(rps, 10, 16)
	if err != nil {
		return xerrors.Label(err, "port")
	}
	rap := netip.AddrPortFrom(ra, uint16(rp64))

	var lap netip.AddrPort
	if len(args) > 1 {
		itf, err := net.InterfaceByName(args[1])
		if err != nil {
			return err
		}
		addrs, err := itf.Addrs()
		if err != nil {
			return xerrors.Label(err, args[1])
		}
		la, err := netip.ParseAddr(addrs[0].String())
		if err != nil {
			return xerrors.Label(err, args[1])
		}
		lap = netip.AddrPortFrom(la, 0)
	}

	c, err := d.DialUDP(ctx, "udp", lap, rap)
	if err != nil {
		return err
	}
	defer c.Close()

	pg := make([]byte, 4<<10)

	if _, err = c.Write(pg[:8]); err != nil {
		return err
	}

	var retx int
	var start time.Time
	for acked, next, tries, win := -1, 1, 0, 1; ctx.Err() == nil; win = 1 {
		c.SetReadDeadline(time.Now().Add(time.Second))
		if n, err := c.Read(pg); err != nil {
			if !errors.Is(err, os.ErrDeadlineExceeded) ||
				tries == 3 {
				return err
			}
			next = acked + 1
			tries += 1
		} else if n != 8 {
			return fmt.Errorf("returned unexpected length: %d", n)
		} else {
			tries = 0
			seq := int(binary.BigEndian.Uint64(pg))
			if seq == 0 {
				start = time.Now()
			}
			if seq <= acked {
				continue
			} else if seq == acked+1 {
				if acked = seq; acked == ExpectedPackets {
					break
				}
				win = PacketWindow - (next - acked) + 1
			} else {
				retx += 1
				next = acked + 1
			}
		}
		for i := 0; i < win && next <= ExpectedPackets; i++ {
			binary.BigEndian.PutUint64(pg, uint64(next))
			if _, err = c.Write(pg[:8]); err != nil {
				return err
			}
			next += 1
		}
	}
	fmt.Print(retx, " retransmits, ",
		ExpectedPackets/time.Now().Sub(start).Seconds(), "pps\n")
	return ctx.Err()
}
