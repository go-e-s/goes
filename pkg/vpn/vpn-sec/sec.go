// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_sec

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xpem"
)

var (
	ErrNoSig       = errors.New("missing signature")
	ErrTooManySigs = errors.New("more than one signature")
)

var Flags = struct {
	PEM string `flag:"pem" usage:"PEM encoded config file containing host private signature and certificate plus any unpublished peer certificates."`
}{
	PEM: "vpn.pem",
}

var MLDSA_Options mldsa.Options

var Schemes = []tls.SignatureScheme{
	tls.Ed25519,
	tls.MLDSA44,
	tls.MLDSA65,
	tls.MLDSA87,
}

var Host struct {
	Sig struct {
		Headers  []map[string]string
		PrivKeys []crypto.PrivateKey
		matchers []func(*x509.Certificate) crypto.PrivateKey
		signers  []func([]byte) ([]byte, error)
	}
	Certs []tls.Certificate
}

var Peer struct {
	Headers []map[string]string
	Certs   []*x509.Certificate
}

var Sign = func([]byte) ([]byte, error) {
	return nil, xerrors.Label(xerrors.Incomplete("signature"), Flags.PEM)
}

func ClientCAs() *x509.CertPool {
	p := x509.NewCertPool()
	for _, c := range Host.Certs {
		p.AddCert(c.Leaf)
	}
	for _, c := range Peer.Certs {
		p.AddCert(c)
	}
	return p
}

var ConfigFile = sync.OnceValue(func() string {
	return ExpandFile(goes.Dir.Config)
})

func ExpandFile(dir string) string {
	if strings.HasPrefix(Flags.PEM, "-") {
		return Flags.PEM
	}
	slashed := filepath.ToSlash(Flags.PEM)
	if strings.HasPrefix(slashed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return Flags.PEM
		}
		return strings.Replace(Flags.PEM, "~", home, 1)
	}
	if filepath.IsAbs(Flags.PEM) ||
		strings.HasPrefix(slashed, "./") ||
		strings.HasPrefix(slashed, "../") {
		return Flags.PEM
	}
	return filepath.Join(dir, Flags.PEM)
}

func RootCAs() (*x509.CertPool, error) {
	if len(Peer.Certs) == 0 {
		p, err := x509.SystemCertPool()
		if err == nil {
			for _, c := range Host.Certs {
				p.AddCert(c.Leaf)
			}
		}
	}
	p := x509.NewCertPool()
	for _, c := range Host.Certs {
		p.AddCert(c.Leaf)
	}
	for _, c := range Peer.Certs {
		p.AddCert(c)
	}
	return p, nil
}

func ScanConfigPEM() error {
	fn := ConfigFile()
	err := xpem.Scan(fn, pemscanner)
	if err != nil {
		return err
	}
	if n := len(Host.Sig.signers); n == 0 {
		err = ErrNoSig
	} else if n > 1 {
		err = ErrTooManySigs
	} else {
		Sign = Host.Sig.signers[0]
	}
	if len(Host.Certs) == 0 {
		err = xerrors.Incomplete("certificate")
	}
	return xerrors.Label(err, Flags.PEM)
}

func ScanConfigAndOptionalStatePEM() error {
	err := ScanConfigPEM()
	if err != nil {
		return err
	}
	cf := ConfigFile()
	sf := StateFile()
	if sf == cf {
		return nil
	}
	err = xpem.Scan(sf, pemscanner)
	if err != nil {
		return err
	}
	return xerrors.Suppress(err, fs.ErrNotExist)
}

func StateFile() string {
	return ExpandFile(goes.Dir.State)
}

func pemscanner(blk *pem.Block) error {
	switch blk.Type {
	case xpem.BlockTypeCertificate:
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			return err
		}
		var found bool
		for _, m := range Host.Sig.matchers {
			priv := m(c)
			if priv == nil {
				continue
			}
			Host.Certs = append(Host.Certs,
				tls.Certificate{
					Certificate: [][]byte{c.Raw},
					PrivateKey:  priv,
					Leaf:        c,

					SupportedSignatureAlgorithms: Schemes,
				})
			found = true
			break
		}
		if !found {
			Peer.Headers = append(Peer.Headers, blk.Headers)
			Peer.Certs = append(Peer.Certs, c)
		}
	case xpem.BlockTypePrivateKey:
		v, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
		if err != nil {
			return err
		}
		Host.Sig.Headers = append(Host.Sig.Headers, blk.Headers)
		switch t := v.(type) {
		// case *rsa.PrivateKey:
		// case *ecdsa.PrivateKey:
		case ed25519.PrivateKey:
			Host.Sig.PrivKeys = append(Host.Sig.PrivKeys, t)
			pub := t.Public().(ed25519.PublicKey)
			Host.Sig.matchers = append(Host.Sig.matchers,
				func(c *x509.Certificate) crypto.PrivateKey {
					cpub, ok := c.
						PublicKey.(ed25519.PublicKey)
					if ok && bytes.Equal(cpub, pub) {
						return t
					}
					return nil
				})
			Host.Sig.signers = append(Host.Sig.signers,
				func(data []byte) ([]byte, error) {
					return ed25519.Sign(t, data), nil
				})
		// case *ecdh.PrivateKey:
		case *mldsa.PrivateKey:
			Host.Sig.PrivKeys = append(Host.Sig.PrivKeys, t)
			pub := t.Public().(*mldsa.PublicKey)
			Host.Sig.matchers = append(Host.Sig.matchers,
				func(c *x509.Certificate) crypto.PrivateKey {
					cpub, ok := c.
						PublicKey.(*mldsa.PublicKey)
					if ok && cpub.Equal(pub) {
						return t
					}
					return nil
				})
			Host.Sig.signers = append(Host.Sig.signers,
				func(data []byte) ([]byte, error) {
					return t.Sign(nil, data, &MLDSA_Options)
				})
		default:
			err = fmt.Errorf("%T: %w", t, xerrors.ErrUnsupported)
		}
	}
	return nil
}
