// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2024-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package dig

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	resolv_conf "github.com/platinasystems/goes/v2/pkg/xnet/resolv-conf"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
)

const defaultPort = 53
const defaultHttpsPort = 443
const defaultNetwork = "udp"

var hmacs = []string{"md5", "sha1", "sha224", "sha256", "sha384", "sha512"}

type dig struct {
	buf []byte
	nss []string

	flags Flags

	opts Options

	rc *resolv_conf.ResolvConf
	d  xdns.ResolverDial
	c  net.Conn
}

func Feature(ctx context.Context, args []string) error {
	var (
		dig dig
		err error
	)

	if dig.rc, err = resolv_conf.New(); err != nil {
		return err
	}
	xdns.TLSConfig.InsecureSkipVerify = dig.rc.Options.Bool["skip"]

	if args, dig.nss, err = dig.flags.parse(args); err != nil {
		return err
	}

	ver, err := program.MainVersion()
	if err != nil {
		return err
	}
	if dig.flags.PrintVersion {
		fmt.Println(ver)
		return nil
	}

	if len(args) == 0 {
		return xerrors.Incomplete("host")
	} else if len(dig.nss) == 0 {
		if dig.nss = dig.rc.Nameservers; len(dig.nss) == 0 {
			dig.nss = resolv_conf.LocalhostAddrs()
		}
	}

	dig.buf = xdnsmessage.MakeBuffer()

	dig.opts = makeOptions()
	if !dig.flags.NoRC {
		if err = dig.opts.rc(dig.flags.OptRC); err != nil {
			return err
		}
	}

	cmd := strings.Join(args, " ")

	if args, err = dig.opts.parse(args); err != nil {
		return err
	}

	dig.c, err = xdns.NewResolverDial(dig.nss...)(ctx, "tcp", "")
	if err != nil {
		return err
	}
	defer func() {
		if dig.c != nil {
			dig.c.Close()
			dig.c = nil
		}
	}()

	if !dig.opts.has("short") && dig.opts.has("cmd") {
		fmt.Println("; <<>> goes-dig", ver, "<<>>", cmd)
		fmt.Println()
		fmt.Println(";; global options:", dig.opts)
	}

	if len(dig.flags.BatchFile) > 0 {
		err = dig.batch(ctx)
	} else {
		err = dig.queryall(ctx, args)
	}
	return err
}

func (dig *dig) batch(ctx context.Context) error {
	var err error
	var sc *bufio.Scanner
	if dig.flags.BatchFile == "-" {
		sc = bufio.NewScanner(os.Stdin)
	} else if f, err := os.Open(dig.flags.BatchFile); err == nil {
		defer f.Close()
		sc = bufio.NewScanner(f)
	} else {
		return err
	}
	for err == nil && sc.Scan() {
		line := sc.Text()
		if len(line) == 0 ||
			strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, ";") {
			continue
		}
		args := strings.Fields(line)
		err = dig.queryall(ctx, args)
	}
	return err
}

func (dig *dig) isReady() bool {
	return len(dig.flags.QueryName) > 0 ||
		(dig.flags.QueryAddress.IsValid() &&
			!dig.flags.QueryAddress.IsUnspecified())
}

// ask next query
func (dig *dig) query(ctx context.Context) error {
	var err error
	var rsp xdnsmessage.Message
	var uss []xdnsmessage.UniqueString
	c := dig.flags.Class
	t := dig.flags.Type
	if dig.flags.QueryAddress.IsValid() &&
		!dig.flags.QueryAddress.IsUnspecified() {
		c = xdnsmessage.ClassINET
		t = xdnsmessage.TypePTR
		s := xdnsmessage.Reverse(dig.flags.QueryAddress)
		us := xdnsmessage.MakeUniqueString(s)
		uss = append(uss, us)
	} else {
		fqdns := dig.rc.FQDN(dig.flags.QueryName)
		uss = make([]xdnsmessage.UniqueString, len(fqdns))
		for i, fqdn := range fqdns {
			uss[i] = xdnsmessage.MakeUniqueString(fqdn)
		}
	}
	if len(uss) == 0 {
		return xerrors.Incomplete("name|address")
	}
	q := xdnsmessage.NewQuery(dig.opts.has("recurse"), uss[0], c, t)
	if dig.buf, err = q.AppendTo(dig.buf[:0]); err != nil {
		return err
	}
	beg := time.Now()
	dl := beg.Add(time.Second)
	if val, ok := dig.opts.uintValue("timeout"); ok {
		if val == 0 {
			val = 1
		}
		dl = beg.Add(time.Duration(val) * time.Second)
	}
	dlctx, cancel := context.WithDeadline(ctx, dl)
	dig.buf, err = xdns.Ask(dlctx, dig.c, dig.buf)
	cancel()
	if err != nil {
		return err
	}
	end := time.Now()
	if err = rsp.UnmarshalBinary(dig.buf); err != nil {
		return err
	}
	if rsp.ID != q.ID {
		return fmt.Errorf("id %d != %d", rsp.ID, q.ID)
	}
	short := dig.opts.has("short")
	comments := dig.opts.has("comments")
	if !short {
		if comments {
			fmt.Println(";; Got answer:")
			fmt.Print(";; ->>HEADER<<- opcode: ", rsp.OpCode)
			fmt.Print(", status: ", rsp.RCode)
			fmt.Printf(", id: %d", rsp.ID)
			fmt.Println()
			fmt.Printf(";; flags: %s", rsp.HF)
			fmt.Printf("; QUERY: %d", len(rsp.Questions))
			fmt.Printf(", ANSWER: %d", len(rsp.Answers))
			fmt.Printf(", AUTHORITY: %d", len(rsp.Authorities))
			fmt.Printf(", ADDITIONAL: %d", len(rsp.Additionals))
			fmt.Println()
			fmt.Println()
		}
		if dig.opts.has("additional") && len(rsp.Additionals) > 0 {
			if comments {
				fmt.Println(";; OPT PSEUDOSECTION:")
			}
			for _, a := range rsp.Additionals {
				edns := a.Seconds()
				fmt.Print("; EDNS: version: ",
					xdnsmessage.EDNSVersion(edns))
				if xdnsmessage.HasEDNS0DNSSECOK(edns) {
					fmt.Print(" do")
				}
				mbz := xdnsmessage.EDNS0MBZ(edns)
				n := uint16(a.Class)
				if mbz != 0 {
					fmt.Printf("; MBZ: %#.4x, udp: %d\n", mbz, n)
				} else {
					fmt.Println("; udp:", n)
				}
			}
		}
		if dig.opts.has("question") && len(rsp.Questions) > 0 {
			if comments {
				fmt.Println(";; QUESTION SECTION:")
			}
			for _, q := range rsp.Questions {
				fmt.Printf(";%-31s", q.Name)
				fmt.Printf("%-8s", q.Class)
				fmt.Printf("%-s\n", q.Type)
			}
			if comments {
				fmt.Println()
			}
		}
	}
	if dig.opts.has("answer") && len(rsp.Answers) > 0 {
		if !short && comments {
			fmt.Println(";; ANSWER SECTION:")
		}
		for _, a := range rsp.Answers {
			if short {
				fmt.Print(a)
				continue
			}
			fmt.Printf("%-24s", a.Name)
			fmt.Printf("%-8d", a.Seconds())
			fmt.Printf("%-8s", a.Class)
			fmt.Printf("%-8s", a.Type())
			xdnsmessage.LineWrap(os.Stdout, a.String(), 24+8+8+8)
		}
		if comments {
			fmt.Println()
		}
	}
	if !short && dig.opts.has("authority") &&
		len(rsp.Authorities) > 0 {
		if comments {
			fmt.Println(";; AUTHORITY SECTION:")
		}
		for _, a := range rsp.Authorities {
			fmt.Printf("%-24s", a.Name)
			fmt.Printf("%-8d", a.Seconds())
			fmt.Printf("%-8s", a.Class)
			fmt.Printf("%-8s", a.Type())
			xdnsmessage.LineWrap(os.Stdout, a.String(), 24+8+8+8)
		}
		if comments {
			fmt.Println()
		}
	}
	if !short && dig.opts.has("stats") {
		ef := end.Format("Mon Jan 01 15:04:05 MST 2006")
		fmt.Print(";; Query time: ")
		dur := end.Sub(beg)
		if dig.flags.MicroSecs {
			fmt.Println(dur.Microseconds(), "µsec")
		} else {
			fmt.Println(dur.Milliseconds(), "msec")
		}
		fmt.Println(";; SERVER(s):", strings.Join(dig.nss, ", "))
		fmt.Println(";; WHEN:", ef)
		fmt.Println(";; MSG SIZE:", len(dig.buf))
	}
	return nil
}

func (dig *dig) queryall(ctx context.Context, args []string) (err error) {
	for err == nil && len(args) > 0 {
		if strings.HasPrefix(args[0], "@") {
			ns := strings.TrimPrefix(args[0], "@")
			dig.c.Close()
			dig.c, err = xdns.NewResolverDial(ns)(ctx, "tcp", "")
			args = args[1:]
		} else if strings.HasPrefix(args[0], "-") {
			if dig.isReady() {
				err = dig.query(ctx)
				continue
			}
			s := strings.TrimLeft(args[0], "-")
			args = args[1:]
			switch s {
			case "c":
				if len(args) == 0 {
					err = xerrors.Incomplete("class")
				} else {
					dig.flags.Class, err = xdnsmessage.
						ClassNamed(args[0])
					args = args[1:]
				}
			case "q":
				if len(args) == 0 {
					err = xerrors.Incomplete("query-name")
				} else {
					dig.flags.QueryName = args[0]
					fmt.Println("q:", dig.flags.QueryName)
					args = args[1:]
				}
			case "t":
				if len(args) == 0 {
					err = xerrors.Incomplete("type")
				} else {
					dig.flags.Type, err = xdnsmessage.
						TypeNamed(args[0])
					args = args[1:]
				}
			case "x":
				if len(args) == 0 {
					err = xerrors.Incomplete("query-address")
				} else {
					dig.flags.QueryAddress, err = netip.
						ParseAddr(args[0])
					args = args[1:]
				}
			default:
				err = xerrors.Invalid("flag", s)
			}
		} else if strings.HasPrefix(args[0], "+") {
			args, err = dig.opts.parse(args)
		} else if c, e := xdnsmessage.ClassNamed(args[0]); e == nil {
			dig.flags.Class = c
			args = args[1:]
		} else if t, e := xdnsmessage.TypeNamed(args[0]); e == nil {
			dig.flags.Type = t
			args = args[1:]
		} else if dig.isReady() {
			err = dig.query(ctx)
		} else {
			dig.flags.QueryName = args[0]
			args = args[1:]
		}
	}
	if err == nil && dig.isReady() {
		err = dig.query(ctx)
	}
	return
}
