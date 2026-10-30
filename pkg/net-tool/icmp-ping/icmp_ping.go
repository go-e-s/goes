// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package icmp_ping

import (
	"context"
	"flag"
	"fmt"
	"net"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
	pro_bing "github.com/prometheus-community/pro-bing"
)

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		Count      int           `flag:"c" usage:"Count. (<1 infinite)"`
		Interval   time.Duration `flag:"i" usage:"Interval."`
		TTL        int           `flag:"l" usage:"Time To Live."`
		Privileged bool          `flag:"p" usage:"Privileged, raw ICMP."`
		Quiet      bool          `flag:"q" usage:"Quiet."`
		Size       int           `flag:"s" usage:"Size."`
		Timeout    time.Duration `flag:"t" usage:"Timeout regardless of how many received packets."`
	}{
		Count:    -1,
		Interval: time.Second,
		TTL:      64,
		Size:     24,
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "NETCAT"
	flagset.Struct(&flags)
	err := flagset.Parse(args[1:], `
usage: PING [-flags] [host]
Send ICMP ECHO_REQUEST packets. (default localhost)

`, flagset)
	if err != nil {
		return err
	}
	if flags.Timeout == 0 {
		c := flags.Count
		if c == 0 {
			c = 100000
		}
		flags.Timeout = time.Duration(c) *
			(flags.Interval + (3 * time.Second))
	}

	rc, err := resolv_conf.New()
	if err != nil {
		return err
	}
	xdns.TLSConfig.InsecureSkipVerify = rc.Options.Bool["skip"]
	r := xdns.NewResolver(rc.Nameservers...)

	host := "localhost"
	if args = flag.Args(); len(args) > 0 {
		host = rc.FQDN(args[0])[0]
	}

	nw := "ip"
	addrs, err := r.LookupNetIP(ctx, nw, host)
	if err != nil {
		return err
	}
	ipaddr := &net.IPAddr{
		IP: net.IP(addrs[0].AsSlice()),
	}
	if addrs[0].Is4() {
		nw = "ip4"
	} else if addrs[0].Is6() {
		nw = "ip6"
	}

	pinger := pro_bing.New(host)
	pinger.Count = flags.Count
	pinger.Interval = flags.Interval
	pinger.Size = flags.Size
	pinger.Timeout = flags.Timeout
	pinger.TTL = flags.TTL

	pinger.SetNetwork(nw)
	pinger.SetIPAddr(ipaddr)
	pinger.SetPrivileged(flags.Privileged)

	/* e.g.
	PING localhost (127.0.0.1): 56 data bytes
	64 bytes from 127.0.0.1: icmp_seq=0 ttl=64 time=0.082 ms
	64 bytes from 127.0.0.1: icmp_seq=1 ttl=64 time=0.151 ms
	64 bytes from 127.0.0.1: icmp_seq=2 ttl=64 time=0.134 ms

	--- localhost ping statistics ---
	3 packets transmitted, 3 packets received, 0.0% packet loss
	round-trip min/avg/max/stddev = 0.082/0.122/0.151/0.029 ms
	*/
	if flags.Quiet {
		pinger.OnDuplicateRecv = onDuplicateQuiet
		pinger.OnFinish = onFinishQuiet
		pinger.OnRecv = onRecvQuiet
		pinger.OnSetup = func() {}
	} else {
		pinger.OnDuplicateRecv = onDuplicate
		pinger.OnRecv = onRecv
		pinger.OnFinish = onFinish
		pinger.OnSetup = func() { onSetup(host, pinger) }
	}
	if goes.Verbose.IsEnabled() {
		pinger.OnSend = onSendVerbose
	} else {
		pinger.OnSend = onSend
	}

	return pinger.RunWithContext(ctx)
}

func onDuplicate(pkt *pro_bing.Packet) {
	fmt.Printf("%d bytes from %s: icmp_seq=%d time=%v ttl=%v (DUP!)\n",
		pkt.Nbytes, pkt.IPAddr, pkt.Seq, pkt.Rtt, pkt.TTL)
}

func onDuplicateQuiet(pkt *pro_bing.Packet) {}

func onFinish(stats *pro_bing.Statistics) {
	fmt.Printf("\n--- %s ping statistics ---\n", stats.Addr)
	fmt.Printf("%d packets transmitted, %d packets received, %.1f%s\n",
		stats.PacketsSent, stats.PacketsRecv, stats.PacketLoss,
		"% packet loss")
	fmt.Printf("round-trip min/avg/max/stddev = %v/%v/%v/%v\n",
		stats.MinRtt, stats.AvgRtt, stats.MaxRtt, stats.StdDevRtt)
}

func onFinishQuiet(stats *pro_bing.Statistics) {}

func onRecv(pkt *pro_bing.Packet) {
	fmt.Printf("%d bytes from %v; icmp_seq=%d ttl=%d time=%v\n",
		pkt.Nbytes, pkt.IPAddr, pkt.Seq, pkt.TTL, pkt.Rtt)
}

func onRecvQuiet(pkt *pro_bing.Packet) {}

func onSend(pkt *pro_bing.Packet) {}

func onSendVerbose(pkt *pro_bing.Packet) {
	goes.Verbose.Printf("%d bytes to %v; icmp_seq=%d\n",
		pkt.Nbytes, pkt.IPAddr, pkt.Seq)
}

func onSetup(host string, pinger *pro_bing.Pinger) {
	fmt.Printf("PING %s (%v); %d data bytes\n",
		host, pinger.IPAddr(), pinger.Size)
}
