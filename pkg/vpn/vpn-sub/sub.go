// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_sub

import (
	"context"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/x509"
	"fmt"
	"net/netip"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
	vpn_label "github.com/platinasystems/goes/v2/pkg/vpn/vpn-label"
	vpn_resolve "github.com/platinasystems/goes/v2/pkg/vpn/vpn-resolve"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xnet"
)

const AllZones = 255

type Subscriber struct {
	Id   vpn_id.Id
	Addr netip.Addr
	Port uint16

	// Most to least Cert.Subject.CommonName
	ExchangePrecedence []string

	// Complete ASN.1 DER content
	// (CSR, signature algorithm and signature).
	DER []byte

	Cert *x509.Certificate `json:"-"`
	CB   cipher.Block      `json:"-"`
	GCM  cipher.AEAD       `json:"-"`

	// [mlkem.DecapsulationKey768].EncapsulationKey.Bytes
	EncapKey []byte

	SharedKey []byte `json:"-"`

	FromMeLabel []byte `json:"-"`
	ToMeLabel   []byte `json:"-"`

	// Exchanges set “AP” of each guest.
	// A guest only sets “AP” of its exchange(s).
	AP netip.AddrPort `json:"-"`

	// LastTick of Exchange hello reply or
	// Whois reply of unchecked in Subscriber
	LastTick uint64 `json:"-"`

	// Guest eXchange Index
	GXI int `json:"-"`

	Zones uint8 `json:"-"`
}

type ByAddress map[netip.Addr]*Subscriber
type ByName map[string]*Subscriber
type ByIndex map[int]*Subscriber
type List []*Subscriber

func (p *List) Append(sub *Subscriber) {
	*p = append(*p, sub)
}

func New(c *x509.Certificate) *Subscriber {
	return &Subscriber{
		DER:  c.Raw,
		Cert: c,
	}
}

func (sub *Subscriber) Format(w fmt.State, verb rune) {
	fmt.Fprint(w, sub.Name(), ";", sub.Id)
	if sub.Addr.IsValid() {
		fmt.Fprint(w, ";", sub.Addr)
	}
	if sub.AP.IsValid() {
		fmt.Fprint(w, ";", sub.AP)
	}
	if sub.IsGuest() {
		fmt.Fprint(w, ";guest")
		if len(sub.ExchangePrecedence) > 0 {
			xes := strings.Join(sub.ExchangePrecedence, ",")
			fmt.Fprint(w, ";on:", xes)
		}
	} else {
		fmt.Fprint(w, ";exchange;port:", sub.Port)
	}
}

func (sub *Subscriber) Cmp(peer *Subscriber) (r int) {
	if sub == nil {
		if peer != nil {
			r = -1
		}
	} else if peer == nil {
		r = 1
	} else if subS, peerS := sub.Name(), peer.Name(); subS < peerS {
		r = -1
	} else if subS > peerS {
		r = 1
	}
	return
}

func (sub *Subscriber) HelloCheck(m *xnet.Msg) (err error) {
	m.Data = vpn_label.Trunc(m.Data)
	if len(m.Data) < 2*8 {
		err = xerrors.Incomplete("hello from", sub)
	} else if !sub.Verify(m.Data) {
		err = xerrors.Invalid("hello from", sub)
	}
	return
}

func (sub *Subscriber) IsGuest() bool {
	return len(sub.EncapKey) > 0
}

func (sub *Subscriber) Name() string {
	return sub.Cert.Subject.CommonName
}

func (sub *Subscriber) Resolve(ctx context.Context) {
	var addr netip.Addr
	var ok bool
	var err error

	name := sub.Name()
	if sub.AP.IsValid() {
		goes.Errata.Println(name, "already", sub.AP)
		return
	}
	sub.AP = netip.AddrPort{}
	port := sub.Port
	if port == 0 {
		goes.Errata.Println(name, "unassigned port")
		return
	}
	switch {
	case len(sub.Cert.IPAddresses) > 0:
		addr, ok = netip.AddrFromSlice(sub.Cert.IPAddresses[0])
		if !ok {
			goes.Errata.Println(name, "IPAddresses[0] invalid")
			return
		}
	case len(sub.Cert.URIs) > 0:
		uri := sub.Cert.URIs[0]
		if s := uri.Port(); len(s) > 0 && port == 0 {
			if _, err = fmt.Sscan(s, &port); err != nil {
				port = 0
			}
		}
		addr, err = vpn_resolve.Addr(ctx, uri.Hostname())
	case len(sub.Cert.DNSNames) > 0:
		addr, err = vpn_resolve.Addr(ctx, sub.Cert.DNSNames[0])
	default:
		addr, err = vpn_resolve.Addr(ctx, name)
	}
	if err != nil {
		goes.Errata.Println(name, err)
		return
	}
	if addr.Is4In6() {
		addr = addr.Unmap()
	}
	sub.AP = netip.AddrPortFrom(addr, port)
	goes.Trace.Println("resolved", sub)
}

func (sub *Subscriber) Ticks(now uint64) uint64 {
	if sub.LastTick == 0 {
		return 0
	}
	if now < sub.LastTick {
		// wrap
		return now + ((1<<64 - 1) - sub.LastTick)
	}
	return now - sub.LastTick
}

// Parse [Subscriber.Cert] from [Subscriber.DER] and validate signature.
func (sub *Subscriber) Validate() error {
	var err error
	sub.Cert, err = xerrors.MarkResult(x509.ParseCertificate(sub.DER))
	if err != nil {
		return err
	}
	switch sub.Cert.SignatureAlgorithm {
	case x509.UnknownSignatureAlgorithm:
		err = xerrors.Invalid(sub.Name(), "signature")
	case x509.PureEd25519:
		if _, ok := sub.Cert.PublicKey.(ed25519.PublicKey); !ok {
			err = fmt.Errorf("%q: %w signature (%T)",
				sub.Name(), xerrors.ErrInvalid,
				sub.Cert.PublicKey)
		}
	default:
		err = xerrors.Unsupported(sub.Name(), "signature")
	}
	return err
}

// Verify data with appended signature.
func (sub *Subscriber) Verify(data []byte) bool {
	switch sub.Cert.SignatureAlgorithm {
	case x509.PureEd25519:
		if n := len(data); n >= ed25519.SignatureSize {
			i := n - ed25519.SignatureSize
			pub := sub.Cert.PublicKey.(ed25519.PublicKey)
			return ed25519.Verify(pub, data[:i], data[i:])
		}
	}
	return false
}
