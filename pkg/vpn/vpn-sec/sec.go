// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_sec

import (
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xpem"
)

type DecodedCert struct {
	Headers map[string]string
	*x509.Certificate
}

var ConfigCerts, StateCerts []*DecodedCert

type DecodedSig struct {
	Headers map[string]string
	crypto.Signer
	Verifier x509.Certificate
}

var ConfigSigs, StateSigs []*DecodedSig

var PIV crypto.Signer
var Sign = func([]byte) ([]byte, error) {
	return nil, xerrors.Incomplete("signature")
}

var Flags = struct {
	PEM string `flag:"pem" usage:"PEM encoded config file containing host private signature and certificate plus any unpublished peer certificates."`

	ClientCN string `flag:"client-cn" usage:"REST client common name or $SSL_CLIENT_CN."`
	ServerCN string `flag:"server-cn" usage:"REST server common name or $SSL_SERVER_CN."`
}{
	PEM: "vpn.pem",
}

func init() {
	if s, ok := os.LookupEnv("SSL_CLIENT_CN"); ok {
		Flags.ClientCN = s
	} else if s, ok = os.LookupEnv("USER"); ok && s != "root" {
		Flags.ClientCN = s
	} else if hn, err := os.Hostname(); err == nil {
		if dot := strings.Index(hn, "."); dot > 0 {
			Flags.ClientCN = hn[:dot]
		} else {
			Flags.ClientCN = hn
		}
	}
	if s, ok := os.LookupEnv("SSL_SERVER_CN"); ok {
		Flags.ServerCN = s
	}
}

var ConfigFile = sync.OnceValue(func() string {
	return ExpandFile(goes.Dir.Config)
})

var MLDSA_Options mldsa.Options

var SignatureSchemes = []tls.SignatureScheme{
	tls.Ed25519,
	tls.MLDSA44,
	tls.MLDSA65,
	tls.MLDSA87,
}

var TLSConfig = tls.Config{
	MinVersion: tls.VersionTLS13,
}

// Configure [TLSConfig] after loading [ConfigSigs] and [ConfigCerts];
// then add [StateCerts] to [TLSConfig.ClientCAs].
func Configure() error {
	var err error
	var latest time.Time
	if TLSConfig.RootCAs, err = x509.SystemCertPool(); err != nil {
		return err
	}
	now := time.Now()
	for _, c := range ConfigCerts {
		if c.NotBefore.Compare(now) > 0 {
			continue
		}
		if c.Subject.CommonName == Flags.ServerCN {
			TLSConfig.RootCAs.AddCert(c.Certificate)
		}
		if c.Subject.CommonName == Flags.ClientCN {
			for _, sig := range ConfigSigs {
				if c.IsSameSigner(sig) {
					TLSConfig.Certificates =
						append(TLSConfig.Certificates,
							c.TLSCert(sig.Signer))
					if c.NotAfter.Compare(latest) > 0 {
						setSign(sig.Signer)
						latest = c.NotAfter
					}
				}
			}
		} else if len(Flags.ServerCN) == 0 {
			if TLSConfig.ClientCAs == nil {
				TLSConfig.ClientCAs = x509.NewCertPool()
			}
			TLSConfig.ClientCAs.AddCert(c.Certificate)
		}
	}
	if len(StateCerts) > 0 {
		if TLSConfig.ClientCAs == nil {
			TLSConfig.ClientCAs = x509.NewCertPool()
		}
		for _, c := range StateCerts {
			TLSConfig.ClientCAs.AddCert(c.Certificate)
		}
	}
	return nil
}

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

func ScanConfigFile() error {
	var err error
	fn := ConfigFile()
	ConfigCerts, ConfigSigs, err = ScanFile(fn)
	if err == nil {
		if len(ConfigSigs) == 0 {
			err = xerrors.Unavailable("signature")
		} else if len(ConfigCerts) == 0 {
			err = xerrors.Unavailable("certificate")
		}
	}
	return xerrors.Label(err, fn)
}

func ScanOptionalStateFile() error {
	var err error
	fn := StateFile()
	StateCerts, StateSigs, err = ScanFile(fn)
	return xerrors.Label(xerrors.Suppress(err, fs.ErrNotExist), fn)
}

func ScanFile(fn string) ([]*DecodedCert, []*DecodedSig, error) {
	var certs []*DecodedCert
	var sigs []*DecodedSig
	err := xpem.Scan(fn, func(blk *pem.Block) error {
		switch blk.Type {
		case xpem.BlockTypeCertificate:
			c, err := x509.ParseCertificate(blk.Bytes)
			if err != nil {
				return err
			}
			certs = append(certs, &DecodedCert{blk.Headers, c})
		case xpem.BlockTypePrivateKey:
			v, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
			if err != nil {
				return err
			}
			if sig, ok := v.(crypto.Signer); !ok {
				return fmt.Errorf("%T: %w",
					v, xerrors.ErrUnsupported)
			} else {
				ds := new(DecodedSig)
				ds.Headers = blk.Headers
				ds.Signer = sig
				ds.Verifier.PublicKey = sig.Public()
				sigs = append(sigs, ds)
			}
		}
		return nil
	})
	return certs, sigs, err
}

func StateFile() string {
	return ExpandFile(goes.Dir.State)
}

func (c *DecodedCert) IsSameSigner(sig *DecodedSig) bool {
	return sig.Verifier.CheckSignature(c.SignatureAlgorithm,
		c.RawTBSCertificate,
		c.Signature) == nil
}

func (c *DecodedCert) TLSCert(signer crypto.Signer) tls.Certificate {
	return tls.Certificate{
		SupportedSignatureAlgorithms: SignatureSchemes,

		Certificate: [][]byte{c.Raw},
		PrivateKey:  signer,
		Leaf:        c.Certificate,
	}
}

func setSign(signer crypto.Signer) {
	switch t := signer.(type) {
	case ed25519.PrivateKey:
		Sign = func(data []byte) ([]byte, error) {
			return ed25519.Sign(t, data), nil
		}
	case *mldsa.PrivateKey:
		Sign = func(data []byte) ([]byte, error) {
			return t.Sign(nil, data, &MLDSA_Options)
		}
	default:
		goes.Trace.Printf("can't sign w/ %T", t)
	}
}
