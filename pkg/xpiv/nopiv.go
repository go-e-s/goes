// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build !cgo || (!linux && !darwin)

package xpiv

import (
	"context"
	"crypto"
	"crypto/x509"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

var ErrNoPIV = xerrors.Unavailable("piv")

func ListCards() ([]string, error) {
	return nil, ErrNoPIV
}

func Show(ctx context.Context, args []string) error {
	return ErrNoPIV
}

type Card struct{}

func OpenCardNamed(name string) (*Card, error) {
	return nil, ErrNoPIV
}

func OpenCardNumbered(sn uint) (*Card, error) {
	return nil, ErrNoPIV
}

func (c *Card) Close() error {
	return ErrNoPIV
}

func (c *Card) Signature() (*x509.Certificate, crypto.Signer, error) {
	return nil, nil, ErrNoPIV
}
