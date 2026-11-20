// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xpem

import (
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"text/template"

	"github.com/platinasystems/goes/v2/pkg/complete"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

const (
	BlockTypePrivateKey  = "PRIVATE KEY"
	BlockTypeCertificate = "CERTIFICATE"
)

const TemplateText = `
{{define "sig"}}---
# Private Signature
algorithm: {{.}}
...
{{end}}
{{define "cert"}}---
# Certificate
common_name: {{.Subject.CommonName}}
public_key_algorithm: {{.PublicKeyAlgorithm}}
signature_algorithm: {{.SignatureAlgorithm}}
serial_number: {{.SerialNumber}}
not_before: {{.NotBefore}}
not_after: {{.NotAfter}}{{/*
*/}}{{if .DNSNames}}
dns_names:{{range .DNSNames}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .EmailAddresses}}
email_addresses:{{range .EmailAddresses}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .IPAddresses}}
ip_addresses:{{range .IPAddresses}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .URIs}}
uris:{{range .URIs}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.Organization}}
organization:{{range .Subject.Organization}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.OrganizationalUnit}}
unit:{{range .Subject.OrganizationalUnit}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.StreetAddress}}
street:{{range .Subject.StreetAddress}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.Locality}}
locality:{{range .Subject.Locality}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.Province}}
province:{{range .Subject.Province}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.Country}}
country:{{range .Subject.Country}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.PostalCode}}
postal_code:{{range .Subject.PostalCode}}
- {{.}}{{end}}{{end}}{{/*
*/}}{{if .Subject.ExtraNames}}
extra:{{range .Subject.ExtraNames}}
- type: {{.Type}}
  value: {{.Value}}{{/*
*/}}{{end}}{{end}}
...
{{end}}`

var NewTextTemplate = sync.OnceValues(func() (*template.Template, error) {
	return template.New("show-pem").Parse(TemplateText)
})

var ErrMatch = errors.New("PEM Block Match")

// MatchFunc should return ErrMatch on match, nil if OK,
// or some other error otherwise.
type MatchFunc func(*pem.Block) error

// Append pem encoded blocks to named file or [os.Stdout] if "-".
func AppendFile(fn string, blks ...*pem.Block) error {
	w := os.Stdout
	if fn != "-" {
		oflags := os.O_WRONLY
		mode := os.FileMode(0600)
		st, err := os.Stat(fn)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				err = nil
				oflags |= os.O_CREATE
			} else {
				return err
			}
		} else {
			oflags |= os.O_APPEND
			mode = st.Mode()
		}
		if w, err = os.OpenFile(fn, oflags, mode); err != nil {
			return err
		} else {
			defer w.Close()
		}
	}
	for _, blk := range blks {
		if err := pem.Encode(w, blk); err != nil {
			return err
		}
	}
	return nil
}

func Complete(arg string) []string {
	return complete.Glob(arg+"*.pem", goes.Dir.Config)
}

func ExecuteTemplate(w io.Writer, name string, data any) error {
	t, err := NewTextTemplate()
	if err == nil {
		err = t.ExecuteTemplate(w, name, data)
	}
	return err
}

func FilterFile(fn string, mf MatchFunc) error {
	t := os.Stdout
	var tn string
	var err error

	if fn != "-" {
		mode := fs.FileMode(0600)
		if fi, err := os.Stat(fn); err != nil {
			if fi.IsDir() {
				return xerrors.Invalid(fn)
			}
		} else {
			mode = fi.Mode()
		}
		if x := filepath.Ext(fn); len(x) > 0 {
			tn = fmt.Sprint(strings.TrimSuffix(fn, x), "_", x)
		} else {
			tn = fn + "_"
		}
		t, err = os.OpenFile(tn, os.O_WRONLY|os.O_CREATE, mode)
		if err != nil {
			return err
		}
	}
	if err := Scan(fn, func(blk *pem.Block) error {
		err := mf(blk)
		if err != nil {
			if errors.Is(err, ErrMatch) {
				err = nil
			}
			return err
		}
		return pem.Encode(t, blk)
	}); err != nil {
		return err
	}
	if len(tn) == 0 {
		return nil
	}
	t.Close()
	if err := os.Remove(fn); err != nil {
		return err
	}
	if err := os.Link(tn, fn); err != nil {
		return err
	}
	return os.Remove(tn)
}

type ScanFunc func(*pem.Block) error

// Scan named PEM encoded file or  *.pem named files within named directory.
func Scan(dfn string, sf ScanFunc) error {
	if dfn == "-" {
		return scan(os.Stdin, sf)
	}
	fi, err := os.Stat(dfn)
	if err != nil {
		return err
	}
	var fns []string
	if fi.IsDir() {
		fns, err = filepath.Glob(filepath.Join(dfn, "*.pem"))
		if err != nil {
			return err
		}
	} else {
		fns = []string{dfn}
	}
	for _, fn := range fns {
		f, err := os.Open(fn)
		if err != nil {
			return err
		}
		err = scan(f, sf)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func scan(r io.Reader, sf ScanFunc) error {
	var eof bool
	b := make([]byte, 0, 64<<10)
	for {
		if !eof {
			n, err := r.Read(b[len(b):cap(b)])
			if err != nil {
				if !errors.Is(err, io.EOF) {
					return err
				} else if n == 0 {
					break
				} else {
					eof = true
				}
			}
			b = b[:len(b)+n]
		}
		blk, rem := pem.Decode(b)
		if blk == nil {
			break
		}
		if err := sf(blk); err != nil {
			return err
		}
		b = b[:len(rem)]
		copy(b, rem)
	}
	return nil
}
