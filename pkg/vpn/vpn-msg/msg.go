// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Stream [xnet.Msg]'s between a UDP socket and Rx/Tx channels like this,
//
//	var wg sync.WaitGroup
//	stream, err := NewStream()
//	defer x.Close()
//	wg.Go(func() { stream.RxRoutine(ctx) }
//	wg.Go(func() { stream.TxRoutine(ctx) }
//	...
//	wg.Wait()
package vpn_msg

import (
	"context"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_label "github.com/platinasystems/goes/v2/pkg/vpn/vpn-label"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	"github.com/platinasystems/goes/v2/pkg/xnet"
	"github.com/platinasystems/goes/v2/pkg/xnet/netph"
)

const (
	DefaultRxCap = xnet.BatchCap
	DefaultTxCap = xnet.BatchCap
)

const (
	GCMNonceSize = 12
	GCMTagSize   = 16
	GCMOverhead  = GCMNonceSize + GCMTagSize

	VPNMTU  = netph.ETHMTU - netph.TunPISize
	IP6MTU  = VPNMTU - netph.IP6Size
	UDP6MTU = IP6MTU - netph.UDPSize
	TunMTU  = UDP6MTU - GCMOverhead - vpn_label.Size
)

const Port = 8003

var Flags = struct {
	Port uint `flag:"p" usage:"Port. (or $VPN_EXCHANGE_PORT)"`
}{
	Port: Port,
}

func init() {
	if s, ok := os.LookupEnv("VPN_EXCHANGE_PORT"); ok {
		if u, err := strconv.ParseUint(s, 10, 16); err == nil {
			Flags.Port = uint(u)
		}
	}
}

var pool = xnet.NewMsgPool(netph.ETHMTU)

func Get() *xnet.Msg {
	return pool.Get()
}

// Make a signed, self labeled message containing start and current time stamps.
// If "now" == 0, use [time.Now]'s [time.Time.UnixMicro].
func NewGreeting(start, now int64) (m *xnet.Msg, err error) {
	var sig []byte
	m = Get()
	m.Data = m.Data[:0]
	if now == 0 {
		now = time.Now().UnixMicro()
	}
	m.Data, err = xnet.ByteOrderAppend(m.Data, start)
	if err != nil {
	} else if m.Data, err = xnet.ByteOrderAppend(m.Data, now); err != nil {
	} else if sig, err = vpn_sec.Sign(m.Data); err == nil {
		m.Data = append(m.Data, sig...)
		m.Data = append(m.Data, vpn_label.Self...)
	}
	return
}

func Put(m *xnet.Msg) {
	pool.Put(m)
}

func ReadService(ch chan<- *xnet.Msg, r io.Reader) error {
	return pool.ReadService(ch, r)
}

func WriteService(w io.Writer, ch <-chan *xnet.Msg) error {
	return pool.WriteService(w, ch)
}

type Stream struct {
	RxC  <-chan *xnet.Msg
	TxC  chan<- *xnet.Msg
	rxc  chan<- *xnet.Msg
	sock *net.UDPConn
	txc  <-chan *xnet.Msg
}

// If provided, make rx and tx channel depths cap[0] and cap[1] respectively.
func NewStream(caps ...int) (*Stream, error) {
	sock, err := net.ListenUDP("udp", &net.UDPAddr{
		Port: int(Flags.Port),
	})
	if err != nil {
		return nil, err
	}
	rxcap, txcap := DefaultRxCap, DefaultTxCap
	if ncaps := len(caps); ncaps > 0 {
		rxcap = caps[0]
		if ncaps > 1 {
			txcap = caps[1]
		}
	}
	rxc := make(chan *xnet.Msg, rxcap)
	txc := make(chan *xnet.Msg, txcap)
	return &Stream{
		RxC:  rxc,
		TxC:  txc,
		rxc:  rxc,
		sock: sock,
		txc:  txc,
	}, nil
}

func (stream *Stream) Close() {
	close(stream.TxC)
}

func (stream *Stream) Queue(ctx context.Context, m *xnet.Msg) bool {
	return pool.Queue(ctx, stream.TxC, m)
}

func (stream *Stream) RxRoutine(ctx context.Context) {
	const svc = "stream-rx"
	defer close(stream.rxc)
	goes.Trace.Printf("start %s:%d", svc, Flags.Port)
	err := pool.RecvBatchService(ctx, stream.rxc, stream.sock)
	if err != nil {
		goes.Errata.Printf("quit %s:%d: %v", svc, Flags.Port, err)
	} else {
		goes.Trace.Printf("stopped %s:%d", svc, Flags.Port)
	}
}

func (stream *Stream) TxRoutine(ctx context.Context) {
	const svc = "stream-tx"
	goes.Trace.Printf("start %s:%d", svc, Flags.Port)
	err := pool.SendBatchService(stream.sock, stream.txc)
	if err != nil {
		goes.Errata.Printf("quit %s:%d: %v", svc, Flags.Port, err)
	} else {
		goes.Trace.Printf("stopped %s:%d", svc, Flags.Port)
	}
	stream.sock.Close()
}
