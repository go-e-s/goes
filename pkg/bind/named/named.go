// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2024-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package named

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	named_conf "github.com/platinasystems/goes/v2/pkg/bind/named-conf"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsdb"
	"github.com/platinasystems/goes/v2/pkg/xnet/xdns/xdnsmessage"
	"github.com/platinasystems/goes/v2/pkg/xsync"
)

const (
	DefaultNamedConf = "/etc/named.conf"
	DefaultPorts     = "53"
)

type named struct {
	IPv4        bool   `flag:"4" usage:"Only service IPv4 host addresses."`
	IPv6        bool   `flag:"6" usage:"Only service IPv6 host addresses."`
	PrintConfig bool   `flag:"C" usage:"Print configuration and exit."`
	Options     string `flag:"T" usage:"Commas separated <key>[=<value>] options."`
	Version     bool   `flag:"V" usage:"Print version and exit."`
	ZoneFiles   string `flag:"Z" usage:"Comma separated zone files."`
	File        string `flag:"c" usage:"Configuration file."`
	Ports       string `flag:"p" usage:"Comma separated listening ports."`
	Zone        string `flag:"z" usage:"Default zone."`
	wg          xsync.WaitGroup
}

type namedListener interface {
	net.Listener
	SetDeadline(time.Time) error
}

func Feature(ctx context.Context, args []string) error {
	named := named{
		File:  DefaultNamedConf,
		Ports: DefaultPorts,
		Zone:  ".",
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&named)
	flagset.Label = "NAMED"
	err := flagset.Parse(args[1:], `
usage: NAMED [-flags]
Mimic BIND9's Internet domain name daemon.

`, flagset)
	if err != nil {
		return err
	}
	args = flagset.Args()

	var conf named_conf.Conf

	opt := map[string]string{
		"cert":      "/etc/named.crt",
		"key":       "/etc/named.key",
		"endpoints": "/dns-query,/dns/query",
	}

	if named.Version {
		if s, err := program.MainVersion(); err != nil {
			return err
		} else {
			fmt.Println(s)
			return nil
		}
	}

	if len(named.File) > 0 {
		if conf, err = named_conf.NewConf(named.File); err != nil {
			if !os.IsNotExist(err) ||
				named.File != DefaultNamedConf {
				return err
			}
		}
	}
	if named.PrintConfig {
		fmt.Print(conf)
		return nil
	}

	for _, s := range strings.Split(named.Options, ",") {
		eq := strings.Index(s, "=")
		if eq < 0 {
			opt[s] = "true"
		} else {
			opt[s[:eq]] = s[eq+1:]
		}
	}

	for _, s := range strings.Split(opt["endpoints"], ",") {
		http.HandleFunc(s, named.httpHandler)
	}

	ctx, cancel := context.WithCancel(ctx)

	named.wg.Go(func() { xdnsdb.Server(ctx) })

	if len(named.Zone) > 0 {
		for _, fn := range strings.Split(named.Zone, ",") {
			err = xdnsdb.Include(ctx, named.Zone, fn)
			if err != nil {
				cancel()
				named.wg.Wait()
				return err
			}
		}
	}

	host := ":"
	tcpNW := "tcp"
	udpNW := "udp"
	if named.IPv4 {
		host = "0.0.0.0:"
		tcpNW = "tcp4"
		udpNW = "udp4"
	} else if named.IPv6 {
		host = "[::]:"
		tcpNW = "tcp6"
		udpNW = "udp6"
	}

	for _, s := range strings.Split(named.Ports, ",") {
		if strings.HasPrefix(s, "http=") {
			laddr := host + strings.TrimPrefix(s, "http=")
			srv := &http.Server{Addr: laddr}
			named.wg.Go(func() {
				named.httpShutdown(ctx, srv)
			})
			named.wg.Go(func() {
				named.httpListenAndServe(srv)
			})
		} else if strings.HasPrefix(s, "https=") {
			laddr := host + strings.TrimPrefix(s, "https=")
			srv := &http.Server{Addr: laddr}
			named.wg.Go(func() {
				named.httpShutdown(ctx, srv)
			})
			named.wg.Go(func() {
				named.httpListenAndServe(srv,
					opt["cert"], opt["key"])
			})
		} else if strings.HasPrefix(s, "tls=") {
			laddr := ":" + strings.TrimPrefix(s, "tls=")
			ca, err := tls.LoadX509KeyPair(opt["cert"], opt["key"])
			if err != nil {
				return err
			}
			cfg := &tls.Config{
				MinVersion:   tls.VersionTLS13,
				ClientAuth:   tls.RequestClientCert,
				Certificates: []tls.Certificate{ca},
			}
			ln, err := tls.Listen(tcpNW, laddr, cfg)
			if err != nil {
				return err
			}
			defer ln.Close()
			xln, ok := ln.(namedListener)
			if !ok {
				return errors.New("can't set deadline")
			}
			named.wg.Go(func() {
				named.tcpAccept(ctx, xln)
			})
		} else {
			laddr := ":" + strings.TrimPrefix(s, "dns=")
			if opt["notcp"] != "true" {
				ln, err := net.Listen(tcpNW, laddr)
				if err != nil {
					return err
				}
				defer ln.Close()
				xln, ok := ln.(namedListener)
				if !ok {
					return errors.New("can't set deadline")
				}
				named.wg.Go(func() {
					named.tcpAccept(ctx, xln)
				})
			}
			udpConn, err := net.ListenPacket(udpNW, laddr)
			if err != nil {
				return err
			}
			defer udpConn.Close()
			mch := make(chan *xdnsmessage.Message, 4)
			named.wg.Go(func() {
				named.udpReceive(ctx, udpConn, mch)
			})
			named.wg.Go(func() {
				named.udpService(ctx, udpConn, mch)
			})
		}
	}

	named.wg.Wait()
	return err
}

func (named *named) answer(req *xdnsmessage.Message) *xdnsmessage.Message {
	now := time.Now()
	ans := xdnsmessage.NewMessage()
	ans.Addr = req.Addr
	ans.ID = req.ID
	ans.HF = xdnsmessage.HFResponse
	ans.OpCode = req.OpCode
	ans.Questions = req.Questions
	if len(req.Questions) == 0 {
		ans.RCode = xdnsmessage.RCodeFormatError
	} else if req.OpCode != xdnsmessage.OpCodeQuery {
		ans.RCode = xdnsmessage.RCodeNotImplemented
	} else {
		name := req.Questions[0].Name
		if entries := xdnsdb.Get(name); len(entries) == 0 {
			ans.RCode = xdnsmessage.RCodeNameError
		} else {
			ans.RCode = xdnsmessage.RCodeSuccess
			c := req.Questions[0].Class
			t := req.Questions[0].Type
			for _, entry := range entries {
				if entry.Class != c &&
					c != xdnsmessage.ClassANY {
					continue
				}
				if entry.Type() != t &&
					t != xdnsmessage.TypeANY {
					continue
				}
				if now.After(entry.Deadline) {
					continue
				}
				dur := entry.Deadline.Sub(now)
				r := entry.TypedResource
				ans.Answers = append(ans.Answers,
					xdnsmessage.WireResource{
						Name:          name,
						Duration:      dur,
						Class:         entry.Class,
						TypedResource: r,
					})
			}
		}
	}
	return ans
}

// https://datatracker.ietf.org/doc/html/rfc8484
func (named *named) httpHandler(
	rsp http.ResponseWriter,
	req *http.Request,
) {
	defer req.Body.Close()
	var reqb []byte
	var err error
	switch req.Method {
	case http.MethodGet:
		dnsq := req.URL.Query().Get("dns")
		reqb, err = base64.StdEncoding.DecodeString(dnsq)
	case http.MethodPost:
		reqb, err = io.ReadAll(req.Body)
	default:
		rsp.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		rsp.WriteHeader(http.StatusBadRequest)
		return
	}
	reqm := xdnsmessage.NewMessage()
	defer reqm.Free()
	if err = reqm.UnmarshalBinary(reqb); err != nil {
		rsp.WriteHeader(http.StatusBadRequest)
		return
	}
	rspm := named.answer(reqm)
	defer rspm.Free()
	rsp.Header().Set("Content-Type", "application/dns-message")
	// FIXME Message needs a WriteTo
	rspb, err := rspm.AppendTo(make([]byte, 0, 4<<10))
	if err != nil {
		goes.Errata.Println(err)
		rsp.WriteHeader(http.StatusInternalServerError)
	} else if _, err = rsp.Write(rspb); err != nil {
		goes.Errata.Println(err)
	}
}

func (named *named) httpListenAndServe(srv *http.Server, fns ...string) {
	var err error
	defer goes.Verbose.Println("stopped http", srv.Addr,
		"service:", err)
	goes.Verbose.Println("start http", srv.Addr, "service")
	if len(fns) == 2 {
		err = srv.ListenAndServeTLS(fns[0], fns[1])
	} else {
		err = srv.ListenAndServe()
	}
}

func (named *named) httpShutdown(ctx context.Context, srv *http.Server) {
	const timeout = 3 * time.Second
	defer goes.Verbose.Println("http", srv.Addr, "done")
	<-ctx.Done()
	cctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	goes.Verbose.Println("shutdown http", srv.Addr, "...")
	srv.Shutdown(cctx)
}

func (named *named) tcpAccept(ctx context.Context, xln namedListener) {
	var err error
	la := xln.Addr()
	defer goes.Verbose.Println("stopped tcp", la, "accept:", err)
	goes.Verbose.Println("start tcp", la, "accept")
	for {
		if err = ctx.Err(); err != nil {
			break
		}
		err = xln.SetDeadline(time.Now().Add(time.Second))
		if err != nil {
			break
		}
		conn, err := xln.Accept()
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			}
			break
		}
		named.wg.Go(func() {
			named.tcpService(ctx, conn)
		})
	}
}

func (named *named) tcpService(ctx context.Context, conn net.Conn) {
	ra := conn.RemoteAddr()
	defer goes.Verbose.Println("stopped tcp", ra, "service")
	defer conn.Close()
	data := make([]byte, 4<<10, 4<<10)
	req := xdnsmessage.NewMessage()
	defer req.Free()
	goes.Verbose.Println("start tcp", ra, "service")
	for {
		err := ctx.Err()
		if err != nil {
			break
		}
		err = conn.SetReadDeadline(time.Now().Add(time.Second))
		if err != nil {
			goes.Errata.Println(err)
			break
		}
		n, err := conn.Read(data[:2])
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			} else if !errors.Is(err, io.EOF) {
				goes.Errata.Println(err)
			}
			break
		}
		if n != 2 {
			goes.Errata.Println("underrun")
			break
		}
		err = conn.SetReadDeadline(time.Time{})
		if err != nil {
			goes.Errata.Println(err)
			break
		}
		n = int(binary.BigEndian.Uint16(data))
		n, err = conn.Read(data[:n])
		if err != nil {
			goes.Errata.Println(err)
			break
		}
		if err = req.UnmarshalBinary(data[:n]); err != nil {
			goes.Errata.Println(err)
			break
		}
		ans := named.answer(req)
		b, err := ans.AppendTo(data[2:2])
		if err != nil {
			goes.Errata.Println(err)
			ans.Free()
			break
		}
		n = len(b)
		binary.BigEndian.PutUint16(data, uint16(n))
		if _, err = conn.Write(data[:2+n]); err != nil {
			goes.Errata.Println(err)
		}
		ans.Free()
	}
}

func (named *named) udpReceive(
	ctx context.Context,
	conn net.PacketConn,
	ch chan<- *xdnsmessage.Message,
) {
	defer goes.Verbose.Println("stopped udp receiver")
	defer close(ch)
	data := make([]byte, 4<<10, 4<<10)
	goes.Verbose.Println("start udp receiver")
	for {
		err := ctx.Err()
		if err != nil {
			break
		}
		err = conn.SetReadDeadline(time.Now().Add(time.Second))
		if err != nil {
			goes.Errata.Println(err)
			break
		}
		n, a, err := conn.ReadFrom(data)
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			}
			goes.Errata.Println(err)
			break
		}
		req := xdnsmessage.NewMessage()
		if err = req.UnmarshalBinary(data[:n]); err != nil {
			goes.Errata.Println(err)
			req.Free()
		} else {
			req.Addr = a
			ch <- req
		}
	}
}

func (named *named) udpService(
	ctx context.Context,
	conn net.PacketConn,
	ch <-chan *xdnsmessage.Message,
) {
	defer goes.Verbose.Println("stopped udp message service")
	goes.Verbose.Println("start udp message service")
	data := make([]byte, 4<<10, 4<<10)
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-ch:
			ans := named.answer(req)
			if b, err := ans.AppendTo(data[:0]); err != nil {
				goes.Errata.Println(err)
			} else if _, err = conn.
				WriteTo(b, ans.Addr); err != nil {
				goes.Errata.Println(err)
			}
			req.Free()
			ans.Free()
		}
	}
}
