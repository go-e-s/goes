// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2024-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xdns

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet"
	"github.com/platinasystems/goes/v2/pkg/xpem"
)

var godialer = &net.Dialer{
	Resolver: &net.Resolver{
		PreferGo:     true,
		StrictErrors: true,
	},
}

var Flags struct {
	CertFile string `flag:"cert-file" usage:"$SSL_CERT_FILE, '-' for stdin, full or config relative path of file containing PEM encoded, trusted certificate(s).`
}

var ParentTransport = http.DefaultTransport.(*http.Transport)

var RootCAs = sync.OnceValues(func() (*x509.CertPool, error) {
	p, err := x509.SystemCertPool()
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(goes.Dir.Config); err != nil || !fi.IsDir() {
		return p, nil
	}
	err = xpem.Scan(goes.Dir.Config, func(blk *pem.Block) error {
		if blk.Type != xpem.BlockTypeCertificate {
			return nil
		}
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			return err
		}
		p.AddCert(c)
		return nil
	})
	return p, err
})

var TLSConfig = &tls.Config{
	MinVersion: tls.VersionTLS13,
}

func init() {
	if s, ok := os.LookupEnv("SSL_CERT_FILE"); ok {
		Flags.CertFile = s
	}
}

func Ask(ctx context.Context, c net.Conn, b []byte) ([]byte, error) {
	if dl, ok := ctx.Deadline(); ok {
		if err := c.SetReadDeadline(dl); err != nil {
			return b[:0], err
		}
	}
	if _, ok := c.(net.PacketConn); ok {
		n, err := c.Write(b)
		if err != nil {
			b, err = b[:0], err
		} else if n < len(b) {
			b, err = b[:0], xerrors.Underrun("request")
		} else if n > len(b) {
			b, err = b[:0], xerrors.Overrun("request")
		} else if n, err = c.Read(b[:cap(b)]); err == nil {
			b = b[:n]
		}
		return b, err
	}
	return AskTCP(ctx, c, b)
}

func AskTCP(ctx context.Context, c net.Conn, b []byte) ([]byte, error) {
	var bn [2]byte
	xnet.ByteOrder.PutUint16(bn[:], uint16(len(b)))
	n, err := c.Write(bn[:])
	if err != nil {
		b, err = b[:0], err
	} else if n < 2 {
		b, err = b[:0], xerrors.Underrun("request")
	} else if n > 2 {
		b, err = b[:0], xerrors.Overrun("request")
	} else if n, err = c.Write(b); err != nil {
		b, err = b[:0], err
	} else if n < len(b) {
		b, err = b[:0], xerrors.Underrun("request-body")
	} else if n > len(b) {
		b, err = b[:0], xerrors.Overrun("request-body")
	} else if n, err = io.ReadFull(c, bn[:]); err != nil {
		b, err = b[:0], err
	} else if n < 2 {
		b, err = b[:0], xerrors.Underrun("response-size")
	} else if n > 2 {
		b, err = b[:0], xerrors.Overrun("response-size")
	} else if n = int(xnet.ByteOrder.Uint16(bn[:])); n >= cap(b) {
		b, err = b[:0], xerrors.Overrun("response")
	} else {
		b = b[:n]
		_, err = io.ReadFull(c, b)
	}
	return b, err
}

// Returns a new [net.Dialer] having a new [net.Resolver] configured
// for PreferGo, StrictErrors, and a [NewResolverDial].
func NewDialer(nameservers ...string) *net.Dialer {
	return &net.Dialer{
		Resolver: NewResolver(nameservers...),
	}
}

func NewResolver(nameservers ...string) *net.Resolver {
	return &net.Resolver{
		PreferGo:     true,
		StrictErrors: true,
		Dial:         NewResolverDial(nameservers...),
	}
}

type ResolverDial = func(
	ctx context.Context, network, address string,
) (
	net.Conn, error,
)

// Returns nil with no nameservers;
// [NewDOXDial] with one nameserver;
// or [NewSeqDial] with two or more nameservers.
func NewResolverDial(nameservers ...string) (d ResolverDial) {
	if n := len(nameservers); n == 1 {
		d = NewDOXDial(nameservers[0])
	} else if n > 1 {
		d = NewSeqDial(nameservers)
	}
	return
}

// Return a [net.Resolver.Dial] for a [DOH], [DOT], or [DOI] nameserver.
//
// Nameserver may be:
//
//   - http[s]://name[:port]
//   - tls://name[:port]
//   - name[:port]
//   - address[:port]
//
// Default port:
//
//	http    80
//	https  443
//	tls    853
//	tcp/udp 53
//
// Returns nil for unsupported nameserver.
func NewDOXDial(nameserver string) ResolverDial {
	u, err := url.Parse(nameserver)
	if err == nil && len(u.Scheme) > 0 {
		switch u.Scheme {
		case "http", "https":
			return DOH(nameserver).Dial
		case "tls":
			hp := u.Host
			if len(u.Port()) == 0 {
				hp = net.JoinHostPort(u.Hostname(), "853")
			}
			return DOT(hp).Dial
		case "tcp", "udp":
			hp := u.Host
			if len(u.Port()) == 0 {
				hp = net.JoinHostPort(u.Hostname(), "53")
			}
			return DOI(hp).Dial
		default:
			panic(u.Scheme)
		}
	}
	hp := nameserver
	if _, _, err := net.SplitHostPort(hp); err != nil {
		hp = net.JoinHostPort(hp, "53")
	}
	return DOI(hp).Dial
}

// Tries each dialer in sequence until successful.
type SeqDial []ResolverDial

func NewSeqDial(nameservers []string) ResolverDial {
	seq := make(SeqDial, len(nameservers))
	for i, ns := range nameservers {
		seq[i] = NewDOXDial(ns)
		if seq[i] == nil {
			panic("nil dialer")
		}
	}
	return seq.Dial
}

func (seq SeqDial) Dial(
	ctx context.Context, network, address string,
) (
	c net.Conn, err error,
) {
	for _, d := range seq {
		if d == nil {
			panic("nil dialer")
		}
		if c, err = d(ctx, network, address); err == nil {
			break
		}
	}
	return
}

// Dns-Over-Http
type DOH string

func (doh DOH) Dial(
	ctx context.Context, network, address string,
) (net.Conn, error) {
	tp := ParentTransport.Clone()
	tp.DialContext = godialer.DialContext
	if strings.HasPrefix(doh.String(), "https:") {
		var err error
		TLSConfig.RootCAs, err = RootCAs()
		if err != nil {
			return nil, err
		}
		tp.TLSClientConfig = TLSConfig
	}
	return &dohConn{
		cl:  &http.Client{Transport: tp},
		url: doh.String(),
		req: new(bytes.Buffer),
	}, nil
}

func (doh DOH) String() string {
	return string(doh)
}

type dohConn struct {
	cl  *http.Client
	url string
	req *bytes.Buffer
	rsp *http.Response
	dl  time.Time
	n   int
}

func (doh *dohConn) Close() error {
	doh.cl.CloseIdleConnections()
	return nil
}

func (doh *dohConn) LocalAddr() net.Addr {
	return nil
}

func (doh *dohConn) Read(b []byte) (int, error) {
	if doh.rsp == nil {
		n := doh.req.Len()
		if n < doh.n {
			return 0, xerrors.Incomplete("request", n, "vs", doh.n)
		} else if n > doh.n {
			return 0, xerrors.Overrun("request")
		}
		ctx := context.Background()
		if !doh.dl.IsZero() {
			var zt time.Time
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, doh.dl)
			defer cancel()
			doh.dl = zt
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			doh.url, doh.req)
		if err != nil {
			doh.req.Reset()
			doh.n = 0
			return 0, err
		}
		req.Header.Set("Content-Type", "application/dns-message")
		req.Header.Set("Accept", "application/dns-message")
		if false && len(req.Header.Get("Content-Length")) == 0 {
			req.Header.Set("Content-Length", fmt.Sprint(n))
		}
		doh.rsp, err = doh.cl.Do(req)
		doh.req.Reset()
		doh.n = 0
		if err != nil {
			return 0, err
		} else if doh.rsp == nil {
			return 0, xerrors.Incomplete("response")
		} else if doh.rsp.StatusCode != http.StatusOK {
			err = errors.New(doh.rsp.Status)
			doh.rsp.Body.Close()
			doh.rsp = nil
			return 0, err
		}
	}
	if len(b) == 2 {
		xnet.ByteOrder.PutUint16(b, uint16(doh.rsp.ContentLength))
		return 2, nil
	}
	n, err := doh.rsp.Body.Read(b)
	if errors.Is(err, io.EOF) {
		doh.rsp.Body.Close()
		doh.rsp = nil
		err = nil
	}
	return n, err
}

func (doh *dohConn) RemoteAddr() net.Addr {
	return nil
}

func (doh *dohConn) SetDeadline(t time.Time) error {
	doh.dl = t
	return nil
}

func (doh *dohConn) SetReadDeadline(t time.Time) error {
	doh.dl = t
	return nil
}

func (doh *dohConn) SetWriteDeadline(t time.Time) error {
	return nil
}

func (doh *dohConn) Write(b []byte) (int, error) {
	if n := doh.req.Len(); doh.n == 0 {
		if len(b) < 2 {
			return 0, xerrors.Invalid("request")
		}
		if doh.n = int(xnet.ByteOrder.Uint16(b)); doh.n == 0 {
			return 0, xerrors.Underrun("request")
		} else if len(b) > 2 {
			doh.req.Write(b[2:])
		}
	} else if len(b)+n > doh.n {
		return 0, xerrors.Overrun("request")
	} else {
		doh.req.Write(b)
	}
	return len(b), nil
}

// DNS over IP: UDP (rfc1035) and TCP (rfc7766).
type DOI string

func (doi DOI) Dial(
	ctx context.Context, network, address string,
) (net.Conn, error) {
	s := doi.String()
	c, err := godialer.DialContext(ctx, network, s)
	if err != nil && strings.HasPrefix(network, "tcp") {
		network = strings.Replace(network, "tcp", "udp", 1)
		c, err = godialer.DialContext(ctx, network, s)
	}
	return c, err
}

func (doi DOI) String() string {
	return string(doi)
}

// Dns-Over-TLS (rfc7858)
type DOT string

func (dot DOT) Dial(
	ctx context.Context, network, address string,
) (net.Conn, error) {
	if TLSConfig.RootCAs == nil {
		var err error
		TLSConfig.RootCAs, err = RootCAs()
		if err != nil {
			return nil, err
		}
	}
	return tls.DialWithDialer(godialer, "tcp", dot.String(), TLSConfig)
}

func (dot DOT) String() string {
	return string(dot)
}
