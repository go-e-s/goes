// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_init

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"math"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_sec "github.com/platinasystems/goes/v2/pkg/vpn/vpn-sec"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xpem"
)

const (
	Year    = 365 * 24 * time.Hour
	Longest = 10 * Year
)

// Create PEM encoded x509 certificate file.
func Feature(ctx context.Context, args []string) error {
	flags := struct {
		CommonName       string        `flag:"cn" usage:"Common Name."`
		DomainNames      string        `flag:"domain-names" usage:"Comma separated domain names."`
		Emails           string        `flag:"emails" usage:"Comma separated addresses."`
		Organization     string        `flag:"organization" usage:"aka. company."`
		OrganizationUnit string        `flag:"organization-unit" usage:"aka. department."`
		Signature        string        `flag:"sig" usage:"{ed25519, ml-dsa-44, ml-dsa-65, ml-dsa-87}"`
		SerialNumber     int64         `flag:"serial-number" usage:"New certificate's identifier, random if zero."`
		Street           string        `flag:"street" usage:"e.g. 1313 Mockingbird Lane"`
		City             string        `flag:"locality" usage:"aka. city."`
		State            string        `flag:"province" usage:"aka. state."`
		Country          string        `flag:"country" usage:"Country code."`
		Zip              string        `flag:"postal-code" usage:"aka. zip code."`
		URIs             string        `flag:"uri" usage:"Comma separated URLs."`
		Duration         time.Duration `flag:"duration" usage:"New certificate's life span, e.g. 360s, 60m, or 1h."`
	}{
		Duration:  Year,
		Signature: "ml-dsa-87",
	}
	if s, ok := os.LookupEnv("USER"); ok && s != "root" {
		flags.CommonName = s
	}
	if hn, err := os.Hostname(); err == nil {
		flags.DomainNames = hn
		if len(flags.CommonName) == 0 {
			if dot := strings.Index(hn, "."); dot > 0 {
				flags.CommonName = hn[:dot]
			} else {
				flags.CommonName = hn
			}
		}
	}
	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Struct(&vpn_sec.Flags)
	flagset.CompleteFlag = func(f *flag.Flag, arg string) []string {
		switch f.Name {
		case "pem":
			return xpem.Complete(arg)
		case "sig":
			algs := []string{
				"ed25519",
				"ml-dsa-44",
				"ml-dsa-65",
				"ml-dsa-87",
			}
			if len(arg) == 0 {
				return algs
			}
			return complete.Glossary(algs, arg)
		}
		return nil
	}
	flagset.Label = "VPN-INIT"
	err := flagset.Parse(args[1:], `
usage: VPN-INIT [-flags] [file]
Create signature and certificate in a combined, PEM encoded file.`, "\n\n", flagset)
	if err != nil {
		return err
	}

	dst := vpn_sec.Flags.PEM
	if args = flagset.Args(); len(args) > 0 {
		dst = args[0]
	}
	slashed := filepath.ToSlash(dst)
	if dst != "-" &&
		!strings.HasPrefix(slashed, "/") &&
		!strings.HasPrefix(slashed, "./") &&
		!strings.HasPrefix(slashed, "../") {
		dst = filepath.Join(goes.Dir.Config, dst)
	}

	var priv interface {
		Public() crypto.PublicKey
	}
	var pubalg x509.PublicKeyAlgorithm
	var sigalg x509.SignatureAlgorithm
	switch flags.Signature {
	case "ed25519":
		_, priv, err = ed25519.GenerateKey(nil)
		pubalg = x509.Ed25519
		sigalg = x509.PureEd25519
	case "mldsa44", "ml-dsa-44":
		priv, err = mldsa.GenerateKey(mldsa.MLDSA44())
		pubalg = x509.MLDSA
		sigalg = x509.MLDSA44
	case "mldsa65", "ml-dsa-65":
		priv, err = mldsa.GenerateKey(mldsa.MLDSA65())
		pubalg = x509.MLDSA
		sigalg = x509.MLDSA65
	case "mldsa87", "ml-dsa-87":
		priv, err = mldsa.GenerateKey(mldsa.MLDSA87())
		pubalg = x509.MLDSA
		sigalg = x509.MLDSA87
	default:
		err = xerrors.Unsupported(flags.Signature)
	}
	if err != nil {
		return err
	}
	pub := priv.Public()

	sigder, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}

	sigblk := &pem.Block{
		Type:    xpem.BlockTypePrivateKey,
		Headers: map[string]string{},
		Bytes:   sigder,
	}

	if flags.Duration > Longest {
		return xerrors.Invalid(flags.Duration.String())
	}

	now := time.Now()
	expire := now.Add(flags.Duration)
	t := x509.Certificate{
		IsCA:               true,
		PublicKeyAlgorithm: pubalg,
		SignatureAlgorithm: sigalg,
		NotBefore:          now,
		NotAfter:           expire,
		KeyUsage: x509.KeyUsageDigitalSignature |
			x509.KeyUsageCertSign,
		Subject: pkix.Name{
			CommonName:   flags.CommonName,
			SerialNumber: fmt.Sprint(flags.SerialNumber),
			Organization: strings.Fields(flags.Organization),
			OrganizationalUnit: strings.
				Fields(flags.OrganizationUnit),
			StreetAddress: strings.Fields(flags.Street),
			Locality:      strings.Fields(flags.City),
			Province:      strings.Fields(flags.State),
			Country:       strings.Fields(flags.Country),
			PostalCode:    strings.Fields(flags.Zip),
		},
		DNSNames: strings.Split(flags.DomainNames, ","),
	}

	if len(flags.Emails) > 0 {
		t.EmailAddresses = strings.Split(flags.Emails, ",")
	}

	if len(flags.URIs) > 0 {
		for _, s := range strings.Split(flags.URIs, ",") {
			u, err := url.Parse(s)
			if err != nil {
				return err
			}
			t.URIs = append(t.URIs, u)
		}
	}

	parent := &t

	random := rand.Reader
	if flags.SerialNumber == 0 {
		max := big.NewInt(math.MaxInt64)
		t.SerialNumber, err = rand.Int(random, max)
		if err != nil {
			return xerrors.Mark(err)
		}
	} else {
		t.SerialNumber = big.NewInt(flags.SerialNumber)
	}
	if t.NotBefore.IsZero() {
		t.NotBefore = time.Now()
	}
	if t.NotAfter.IsZero() || t.NotAfter.Before(t.NotBefore) {
		t.NotAfter = t.NotBefore.Add(Longest)
	}

	certder, err := x509.
		CreateCertificate(random, &t, parent, pub, priv)
	if err != nil {
		return err
	}

	certblk := &pem.Block{
		Type:    xpem.BlockTypeCertificate,
		Headers: map[string]string{},
		Bytes:   certder,
	}

	return xpem.AppendFile(dst, sigblk, certblk)
}
