// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_sec

import (
	"crypto"
	"crypto/rand"
	"crypto/sha512"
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

var ConfigCerts, StateCerts, Verifiers []*x509.Certificate
var Signers []crypto.Signer

// Hardware Security Module
// If non-nil, use in TLS certificate instead of [ConfigFile].
var HSMCert *x509.Certificate

var SignatureSchemes = []tls.SignatureScheme{
	tls.PKCS1WithSHA512,
	tls.ECDSAWithP521AndSHA512,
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
			TLSConfig.RootCAs.AddCert(c)
		}
		if HSMCert == nil && c.Subject.CommonName == Flags.ClientCN {
			for i, signer := range Signers {
				if IsSameSigner(Verifiers[i], c) {
					TLSAdd(c, signer)
					if c.NotAfter.Compare(latest) > 0 {
						latest = c.NotAfter
						if i > 0 {
							Signers[i] = Signers[0]
							Signers[0] = signer
						}
					}
				}
			}
		} else if len(Flags.ServerCN) == 0 {
			if TLSConfig.ClientCAs == nil {
				TLSConfig.ClientCAs = x509.NewCertPool()
			}
			TLSConfig.ClientCAs.AddCert(c)
		}
	}
	if len(StateCerts) > 0 {
		if TLSConfig.ClientCAs == nil {
			TLSConfig.ClientCAs = x509.NewCertPool()
		}
		for _, c := range StateCerts {
			TLSConfig.ClientCAs.AddCert(c)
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
	ConfigCerts, err = ScanFile(fn)
	if err == nil {
		if len(Signers) == 0 {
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
	StateCerts, err = ScanFile(fn)
	return xerrors.Label(xerrors.Suppress(err, fs.ErrNotExist), fn)
}

func ScanFile(fn string) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	err := xpem.Scan(fn, func(blk *pem.Block) error {
		switch blk.Type {
		case xpem.BlockTypeCertificate:
			c, err := x509.ParseCertificate(blk.Bytes)
			if err != nil {
				return err
			}
			certs = append(certs, c)
		case xpem.BlockTypePrivateKey:
			if HSMCert != nil {
				break
			}
			v, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
			if err != nil {
				return err
			}
			if signer, ok := v.(crypto.Signer); !ok {
				return fmt.Errorf("%T: %w",
					v, xerrors.ErrUnsupported)
			} else {
				Signers = append(Signers, signer)
				Verifiers = append(Verifiers, &x509.Certificate{
					PublicKey: signer.Public(),
				})
			}
		}
		return nil
	})
	return certs, err
}

// Sign [sha512.Sum512] of data with first [Signers].
func Sign(data []byte) ([]byte, error) {
	if len(Signers) == 0 {
		return nil, xerrors.Incomplete("signature")
	}
	sum := sha512.Sum512(data)
	return Signers[0].Sign(rand.Reader, sum[:], crypto.SHA512)
}

func StateFile() string {
	return ExpandFile(goes.Dir.State)
}

func IsSameSigner(v, c *x509.Certificate) bool {
	return v.CheckSignature(c.SignatureAlgorithm,
		c.RawTBSCertificate,
		c.Signature) == nil
}

func TLSAdd(c *x509.Certificate, signer crypto.Signer) {
	TLSConfig.Certificates = append(TLSConfig.Certificates, tls.Certificate{
		SupportedSignatureAlgorithms: SignatureSchemes,

		Certificate: [][]byte{c.Raw},
		PrivateKey:  signer,
		Leaf:        c,
	})
}
