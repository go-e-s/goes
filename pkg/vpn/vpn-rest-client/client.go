// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/program"
	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
	vpn_label "github.com/platinasystems/goes/v2/pkg/vpn/vpn-label"
	vpn_resolve "github.com/platinasystems/goes/v2/pkg/vpn/vpn-resolve"
	vpn_rest_errors "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-errors"
	vpn_rest_header "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-header"
	vpn_rest_path "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-path"
	vpn_rest_receipt "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-receipt"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	vpn_sub "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sub"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

const (
	DefaultRegistryPort   = "8003"
	DefaultRegistryScheme = "https"
)

type RestVcsCheck struct{}

const (
	ReqDepth = 8
	RspDepth = 8
)

type Client struct {
	bufpool sync.Pool
	Reg     *url.URL
	http.Client
	version string
	IPs     []net.IP

	svrstart int64

	// name, [Id], [netip.Addr], or []byte encoded [Id]'s
	reqC chan any
	// error, *Subscriber, or []byte encoded revised [Id]'s
	rspC chan any
}

func New(reg string) (*Client, error) {
	var err error
	cl := &Client{
		reqC: make(chan any, ReqDepth),
		rspC: make(chan any, RspDepth),
	}

	cl.bufpool.New = func() any { return new(bytes.Buffer) }

	if cl.version, err = program.MainVersion(); err != nil {
		return nil, err
	}
	if cl.Reg, err = url.Parse(reg); err != nil {
		return nil, err
	}
	if len(cl.Reg.Port()) == 0 {
		host := cl.Reg.Hostname()
		cl.Reg.Host = net.JoinHostPort(host, DefaultRegistryPort)
	}
	if len(cl.Reg.Scheme) == 0 {
		cl.Reg.Scheme = DefaultRegistryScheme
	}
	if err = vpn_sec.ScanConfigPEM(); err != nil {
		return nil, err
	}
	rootcas, err := vpn_sec.RootCAs()
	if err != nil {
		return nil, err
	}
	tp := http.DefaultTransport.(*http.Transport).Clone()
	tp.TLSClientConfig = &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: vpn_sec.Host.Certs,
		RootCAs:      rootcas,
	}
	if strings.HasPrefix(cl.Reg.Host, "127.0.0.1") ||
		strings.HasPrefix(cl.Reg.Host, "localhost") {
		tp.TLSClientConfig.InsecureSkipVerify = true
	}
	cl.Client.Transport = tp

	return cl, nil
}

func (cl *Client) BufGet() *bytes.Buffer {
	return cl.bufpool.Get().(*bytes.Buffer)
}

func (cl *Client) BufPut(buf *bytes.Buffer) {
	buf.Reset()
	cl.bufpool.Put(buf)
}

func (cl *Client) CertifyInit() error {
	return xerrors.FIXME("Client.CertifyInit")
	/*FIXME
	rest.bufs.New = func() any { return new(bytes.Buffer) }
	rest.vcsrev = xprogram.VcsRevision.String()

	if cs, err := cert.ClientCerts(); err != nil {
		return err
	} else {
		rest.crt = cs[0]
	}

	if err := sig.Init(); err != nil {
		return err
	}

	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true,
		Certificates: []tls.Certificate{
			{
				Certificate: [][]byte{rest.crt.Raw},
				PrivateKey:  sig.Priv,
			},
		},
	}
	tp := http.DefaultTransport.(*http.Transport).Clone()
	tp.TLSClientConfig = cfg
	rest.Client.Transport = tp
	return nil
	*/
}

func (cl *Client) CheckinExchange(ctx context.Context, port uint16) (
	uint16, error,
) {
	var id uint

	buf := cl.BufGet()
	defer cl.BufPut(buf)

	_, err := cl.Put(ctx, buf, "", nil, vpn_rest_path.CheckinExchange,
		"port", fmt.Sprint(port))
	if err != nil {
		return 0, err
	}
	if _, err = fmt.Fscan(buf, &id, &port); err != nil {
		return 0, err
	}
	vpn_id.Me = vpn_id.Id(id)
	vpn_label.Self = vpn_label.Make(vpn_id.Me, vpn_id.Me)
	return port, nil
}

func (cl *Client) CheckinGuest(
	ctx context.Context, encap []byte, exchanges string,
) (*vpn_rest_receipt.Guest, error) {
	buf := cl.BufGet()
	defer cl.BufPut(buf)

	var kv []string
	if len(exchanges) > 0 {
		kv = []string{"exchanges", exchanges}
	}
	_, err := cl.Put(ctx, buf,
		"application/octet-stream", bytes.NewReader(encap),
		vpn_rest_path.CheckinGuest, kv...)
	if err != nil {
		return nil, err
	}
	receipt := vpn_rest_receipt.NewGuest()
	if err = json.Unmarshal(buf.Bytes(), &receipt); err != nil {
		return receipt, err
	}
	vpn_id.Me = receipt.Id
	vpn_label.Self = vpn_label.Make(vpn_id.Me, vpn_id.Me)
	return receipt, nil
}

func (cl *Client) Close() error {
	close(cl.reqC)
	return nil
}

func (cl *Client) Invite(
	ctx context.Context, name string, cipherText []byte,
) ([]byte, error) {
	buf := cl.BufGet()
	defer cl.BufPut(buf)

	_, err := cl.Request(ctx, http.MethodPut, buf,
		"application/octet-stream", bytes.NewBuffer(cipherText),
		path.Join(vpn_rest_path.Invite, name))
	if err != nil {
		return nil, err
	}
	return bytes.Clone(buf.Bytes()), nil
}

func (cl *Client) Whois(ctx context.Context, v any) (
	*vpn_sub.Subscriber, error,
) {
	var p string
	buf := cl.BufGet()
	defer cl.BufPut(buf)
	switch t := v.(type) {
	case vpn_id.Id:
		p = path.Join(vpn_rest_path.WhoisId, fmt.Sprint(t.Index()))
	case int:
		p = path.Join(vpn_rest_path.WhoisId, fmt.Sprint(t))
	case string:
		p = path.Join(vpn_rest_path.WhoisNamed, fmt.Sprint(t))
	case netip.Addr:
		p = path.Join(vpn_rest_path.WhoisAddressed, t.String())
	default:
		return nil, fmt.Errorf("unsupported %T", v)
	}
	if _, err := cl.Get(ctx, buf, p); err != nil {
		return nil, err
	}
	sub := new(vpn_sub.Subscriber)
	err := json.Unmarshal(buf.Bytes(), sub)
	if err == nil {
		err = sub.Validate()
	}
	return sub, err
}

func (cl *Client) Do(w io.Writer, req *http.Request) (*http.Response, error) {
	req.Header.Set(vpn_rest_header.VcsRevision, cl.version)
	rsp, err := cl.Client.Do(req)
	if err != nil {
		if rsp != nil {
			rsp.Body.Close()
		}
		return nil, fmt.Errorf("rest: %w", err)
	}
	if rsp == nil {
		return nil, vpn_rest_errors.ErrNilResponse
	}
	defer rsp.Body.Close()
	if rsp.StatusCode == http.StatusOK {
		io.Copy(w, rsp.Body)
		return rsp, nil
	}
	sb := new(strings.Builder)
	io.Copy(sb, rsp.Body)
	return rsp, vpn_rest_errors.New(rsp.StatusCode, rsp.Status, sb.String())
}

func (cl *Client) Get(
	ctx context.Context,
	// rsp body
	w io.Writer,
	path string,
	// optional query {key, value} pairs
	kv ...string,
) (*http.Response, error) {
	return cl.Request(ctx, http.MethodGet, w, "", nil, path, kv...)
}

func (cl *Client) Put(
	ctx context.Context,
	// rsp body
	w io.Writer,
	// req content Type and body
	ct string, r io.Reader,
	path string,
	// optional query {key, value} pairs
	kv ...string,
) (*http.Response, error) {
	return cl.Request(ctx, http.MethodPut, w, ct, r, path, kv...)
}

func (cl *Client) Queue(ctx context.Context, v any) (ok bool) {
	select {
	case <-ctx.Done():
	case cl.reqC <- v:
		ok = true
	default:
		goes.Errata.Println("can't queue req:", v)
	}
	return
}

func (cl *Client) QueueReviseIds(ctx context.Context, b []byte) bool {
	var ok bool
	if n := len(b) / vpn_id.Size; n > 0 {
		ok = cl.Queue(ctx, b)
	}
	return ok
}

func (cl *Client) QueueVcsCheck(ctx context.Context) bool {
	return cl.Queue(ctx, RestVcsCheck{})
}

func (cl *Client) QueueWhois(ctx context.Context, subref any) bool {
	return cl.Queue(ctx, subref)
}

func (cl *Client) QueueRsp(ctx context.Context, v any) (ok bool) {
	select {
	case <-ctx.Done():
	case cl.rspC <- v:
		ok = true
	default:
		goes.Errata.Println("can't queue rsp:", v)
	}
	return
}

func (cl *Client) Response() <-chan any {
	return cl.rspC
}

func (cl *Client) Request(
	ctx context.Context,
	method string,
	// rsp body
	w io.Writer,
	// req content Type and body
	ct string, r io.Reader,
	path string,
	// optional query {key, value} pairs
	kv ...string,
) (*http.Response, error) {
	if len(cl.IPs) == 0 {
		if err := cl.WaitForResolution(ctx); err != nil {
			return nil, err
		}
	}

	clone := *cl.Reg
	clone.Path = path
	q := clone.Query()
	for i, n := 0, len(kv); i < n; i += 2 {
		var v string
		if i < n-1 {
			v = kv[i+1]
		}
		q.Set(kv[i], v)
	}
	clone.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, method, clone.String(), r)
	if err != nil {
		return nil, err
	}
	if len(ct) > 0 {
		req.Header.Set("Content-Type", ct)
	}
	return cl.Do(w, req)
}

func (cl *Client) ReviseIds(ctx context.Context, b []byte) error {
	buf := cl.BufGet()
	defer cl.BufPut(buf)
	_, err := cl.Put(ctx, buf,
		"application/octet-stream; big-endian=true",
		bytes.NewReader(b),
		vpn_rest_path.ReviseIds)
	if err == nil {
		copy(b, buf.Bytes())
	}
	return err
}

func (cl *Client) UnixMicroStart(rsp *http.Response) (int64, error) {
	s := rsp.Header.Get(vpn_rest_header.UnixMicroStart)
	if len(s) == 0 {
		return -1, xerrors.Unavailable("registry start time")
	}
	start, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return -1, xerrors.Label(err, "registry start")
	}
	return start, nil
}

// Fetch and install upgrade then return [xerrors.ExitError]
// to force [os.Exit] with [xos.EX_TEMPFAIL].
func (cl *Client) Upgrade(ctx context.Context) error {
	const ocreate = os.O_CREATE | os.O_TRUNC | os.O_WRONLY
	const cantUpgrade = "can't upgrade"
	if program.IsKoApp() {
		return xerrors.Label(vpn_rest_errors.ErrKoApp, cantUpgrade)
	}
	xp := program.Path()
	xpSave := fmt.Sprint(xp, "~")
	xpPlus := fmt.Sprint(xp, "+")
	fi, err := os.Stat(xp)
	if err != nil {
		return xerrors.Label(err, cantUpgrade)
	}
	for _, s := range []string{xpSave, xpPlus} {
		err = os.Remove(s)
		if err != nil && errors.Is(err, fs.ErrPermission) {
			return xerrors.Label(err, cantUpgrade)
		}
	}
	f, err := os.OpenFile(xpPlus, ocreate, fi.Mode())
	if err != nil {
		return xerrors.Label(err, cantUpgrade)
	}
	_, err = cl.Get(ctx, f, vpn_rest_path.MainPlatform())
	f.Close()
	if err != nil {
		return xerrors.Label(err, cantUpgrade)
	}
	if err = os.Link(xp, xpSave); err != nil {
		return xerrors.Label(err, cantUpgrade)
	}
	if err = os.Remove(xp); err != nil {
		return xerrors.Label(err, cantUpgrade)
	}
	if err = os.Link(xpPlus, xp); err != nil {
		return xerrors.Label(err, cantUpgrade)
	}
	return vpn_rest_errors.ExitCompleteUpgrade
}

// REST get registry status to validate version.
// If [http.Response.StatusCode] == [http.StatusUpgradeRequired],
// or the VCS header field doesn't match the client version,
// fetch and install upgrade then return [xerrors.ExitError]
// to force [os.Exit] with [xos.EX_TEMPFAIL].
// Also, validate the registry start header to return [ExitRecheckin]
// on non-zero mismatch.
func (cl *Client) VcsCheck(ctx context.Context) error {
	rsp, err := cl.Get(ctx, io.Discard, vpn_rest_path.ShowStatus)
	if rsp == nil {
		if err == nil {
			err = vpn_rest_errors.ErrNilResponse
		}
	} else if rsp.StatusCode == http.StatusUpgradeRequired {
		err = cl.Upgrade(ctx)
	} else if err != nil {
	} else if rsp.Header.Get(vpn_rest_header.VcsRevision) != cl.version {
		err = cl.Upgrade(ctx)
	} else if start, e := cl.UnixMicroStart(rsp); e != nil {
		err = xerrors.NewExitError(vpn_rest_errors.RestartExitCode,
			vpn_rest_errors.NewRestart(e))
	} else if cl.svrstart == 0 {
		cl.svrstart = start
	} else if cl.svrstart != start {
		err = vpn_rest_errors.ExitRecheckin
	}
	return err
}

func (cl *Client) WaitForResolution(ctx context.Context) error {
	const timeout = time.Minute
	var err error

	hn := cl.Reg.Hostname()
	cl.IPs, err = vpn_resolve.WaitForIt(ctx, "ip", hn, timeout)
	return err
}

func (cl *Client) Service(ctx context.Context) {
	goes.Trace.Println("start whois request service")
	defer goes.Trace.Println("stopped whois request service")
	defer close(cl.rspC)

	for {
		select {
		case <-ctx.Done():
			return
		case v, ok := <-cl.reqC:
			if !ok {
				return
			}
			if b, ok := v.([]byte); ok {
				if err := cl.ReviseIds(ctx, b); err != nil {
					cl.QueueRsp(ctx, err)
				} else {
					cl.QueueRsp(ctx, b)
				}
			} else if _, ok := v.(RestVcsCheck); ok {
				if err := cl.VcsCheck(ctx); err != nil {
					cl.QueueRsp(ctx, err)
				}
			} else if sub, err := cl.Whois(ctx, v); err != nil {
				cl.Queue(ctx, err)
			} else if sub == nil {
				cl.QueueRsp(ctx, errors.New("nil sub"))
			} else {
				cl.QueueRsp(ctx, sub)
			}
		}
	}
}
