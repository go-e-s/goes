// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package show_pem

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xpem"
)

// Print parsed PEM data.
func Feature(ctx context.Context, args []string) error {
	var src string

	flagset := goes.NewFlagSet(args[0])
	flagset.CompleteParm = func(args []string) []string {
		if len(args) > 0 {
			return xpem.Complete(args[0])
		}
		return nil
	}
	flagset.Label = "SHOW-PEM"
	err := flagset.Parse(args[1:], `
usage: SHOW-PEM [-flags] [- | file | dir]
Print parsed PEM data.
If no arg, parse $SSL_CERT_FILE, $SSL_CERT_DIR, or stdin.`)
	if err != nil {
		return err
	}

	if args = flagset.Args(); len(args) > 0 {
		src = args[0]
	} else if s, ok := os.LookupEnv("SSL_CERT_FILE"); ok {
		src = s
	} else if s, ok := os.LookupEnv("SSL_CERT_DIR"); ok {
		src = s
	}

	var lbl string
	if src == "-" {
		lbl = "stdin"
	} else {
		lbl = filepath.Base(src)
	}

	return xpem.Scan(src, func(blk *pem.Block) error {
		var kind string
		var data any
		switch blk.Type {
		case xpem.BlockTypeCertificate:
			kind = "cert"
			c, err := x509.ParseCertificate(blk.Bytes)
			if err != nil {
				return xerrors.Label(err, lbl)
			}
			data = c
		case xpem.BlockTypePrivateKey:
			kind = "sig"
			priv, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
			if err != nil {
				return xerrors.Label(err, lbl)
			}
			switch t := priv.(type) {
			case *rsa.PrivateKey:
				data = "RSA"
			case *ecdsa.PrivateKey:
				data = "ECDSA"
			case ed25519.PrivateKey:
				data = "Ed25519"
			case *ecdh.PrivateKey:
				c := t.Curve()
				if v, ok := c.(fmt.Stringer); ok {
					data = v.String()
				} else {
					data = fmt.Sprintf("%T", c)
				}
			case *mldsa.PrivateKey:
				data = t.PublicKey().Parameters().String()
			default:
				data = fmt.Sprintf("%T", t)
			}
		default:
			return xerrors.Label(xerrors.Unsupported(blk.Type), lbl)
		}
		return xpem.ExecuteTemplate(os.Stdout, kind, data)
	})
}
