// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build cgo && (linux || darwin)

// Package xpiv provides [OpenCardNamed] and [OpenCardNumbered] to retrieve
// and print self signed certificate and signature key generated on a smartcard
// with,
//
//	$ yubico-piv-tool -s 9c -a generate --pin-policy=once --key=KEY \
//		-o ~/ykSN/pub9c.pem
//	$ yubico-piv-tool -a verify-pin -a selfsign -s 9c \
//		-S '/C=COUNTRY/ST=STATE/L=LOCALITY/CN=COMMON NAME/' \
//		--valid-days DAYS -i  ~/ykSN/pub9c.pem -o ~/ykSN/cert9c.pem
//	$ yubico-piv-tool -a import-certificate -s 9c --key=KEY \
//		-i ~/ykSN/cert9c.pem
package xpiv

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"

	"github.com/go-piv/piv-go/v2/piv"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/prompt"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

var ErrNoPIV = errors.New("no PIV cards")

func ListCards() ([]string, error) {
	cards, err := piv.Cards()
	if err == nil && len(cards) == 0 {
		err = ErrNoPIV
	}
	return cards, err
}

// [goes.Feature] to format installed card(s).
func Show(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet(args[0])
	flagset.Label = "SHOW"
	err := flagset.Parse(args[1:], `
usage: SHOW [card]...
Print named or all PIV cards.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	if args = flagset.Args(); len(args) == 0 {
		if args, err = piv.Cards(); err != nil {
			return err
		}
	}
	for _, name := range args {
		c, err := OpenCardNamed(name)
		if err != nil {
			return err
		}
		fmt.Print(c)
		c.Close()
	}
	return err
}

type Card struct {
	name string
	auth piv.KeyAuth
	pin  []byte
	yk   *piv.YubiKey
}

func OpenCardNamed(name string) (*Card, error) {
	yk, err := piv.Open(name)
	if err != nil {
		return nil, err
	}
	sn, err := yk.Serial()
	if err != nil {
		yk.Close()
		return nil, err
	}
	return newCard(name, sn, yk)
}

// Open first card if sn is zero.
func OpenCardNumbered(sn uint) (*Card, error) {
	var name string
	var yk *piv.YubiKey
	cards, err := ListCards()
	if err != nil {
		return nil, err
	}
	for _, name = range cards {
		if yk, err = piv.Open(name); err != nil {
			return nil, err
		}
		if csn, err := yk.Serial(); err != nil {
			return nil, err
		} else if sn == 0 {
			sn = uint(csn)
			break
		} else if uint(csn) == sn {
			break
		}
		yk.Close()
		yk = nil
	}
	if yk == nil {
		return nil, xerrors.NotFound(sn)
	}
	return newCard(name, uint32(sn), yk)
}

func newCard(name string, sn uint32, yk *piv.YubiKey) (*Card, error) {
	ps := fmt.Sprintf("Enter PIN for %q, s/n %d: ", name, sn)
	pin, err := prompt.Input(true, ps)
	if err != nil {
		yk.Close()
		return nil, err
	}
	card := &Card{
		name: name,
		pin:  pin,
		yk:   yk,
	}
	card.auth.PIN = string(pin)
	return card, nil
}

func (c *Card) Close() error {
	defer clear(c.pin)
	return c.yk.Close()
}

func (c *Card) Format(w fmt.State, verb rune) {
	fmt.Fprint(w, c.name, ":\n")
	fmt.Fprint(w, "  Form factor: ")
	if ff, err := c.yk.FormFactor(); err != nil {
		fmt.Fprintln(w, err)
	} else {
		fmt.Fprint(w, ff)
	}

	ver := c.yk.Version()
	fmt.Fprintf(w, "  Version: %d.%d.%d\n", ver.Major, ver.Minor, ver.Patch)

	fmt.Fprint(w, "  Management Key: ")
	if md, err := c.yk.Metadata(c.auth.PIN); err != nil {
		fmt.Fprintln(w, err)
	} else {
		mkey := *md.ManagementKey
		fmt.Fprintf(w, "%#x\n", mkey)
	}

	for _, slot := range []piv.Slot{
		piv.SlotAuthentication,
		piv.SlotSignature,
		piv.SlotKeyManagement,
		piv.SlotCardAuthentication,
	} {
		if cc, err := c.yk.Certificate(slot); err == nil {
			fmt.Fprintf(w, "  Slot %v:\n", slot)
			fmt.Fprint(w, pc{"    ", cc})
		} else if !errors.Is(err, piv.ErrNotFound) {
			fmt.Fprintf(w, "  Slot %v: %v\n", slot, err)
		}
	}
	for k := uint32(0x82); k < 0x95; k++ {
		if slot, ok := piv.RetiredKeyManagementSlot(k); ok {
			if cc, err := c.yk.Certificate(slot); err == nil {
				fmt.Fprintf(w, "  Slot %v:\n", slot)
				fmt.Fprint(w, pc{"    ", cc})
			} else if !errors.Is(err, piv.ErrNotFound) {
				fmt.Fprintf(w, "  Slot %v: %v\n", slot, err)
			}
		}
	}
}

func (c *Card) Signature() (*x509.Certificate, crypto.Signer, error) {
	cc, err := c.yk.Certificate(piv.SlotSignature)
	if err == nil {
		return nil, nil, err
	}
	priv, err := c.yk.PrivateKey(piv.SlotSignature, cc.PublicKey, c.auth)
	return cc, priv.(crypto.Signer), err
}

type pc struct {
	p string
	c *x509.Certificate
}

func (pc pc) Format(w fmt.State, verb rune) {
	fmt.Fprint(w, pls{pc.p, "pub", fmt.Sprintf("%T", pc.c.PublicKey)})
	fmt.Fprint(w, pls{pc.p, "cn", pc.c.Subject.CommonName})
	fmt.Fprint(w, plss{pc.p, "ou", pc.c.Subject.OrganizationalUnit})
	fmt.Fprint(w, plss{pc.p, "o", pc.c.Subject.Organization})
	fmt.Fprint(w, plss{pc.p, "loc", pc.c.Subject.Locality})
	fmt.Fprint(w, plss{pc.p, "st", pc.c.Subject.Province})
	fmt.Fprint(w, plss{pc.p, "co", pc.c.Subject.Country})
}

type pls struct {
	p, l, s string
}

func (pls pls) Format(w fmt.State, verb rune) {
	if len(pls.s) > 0 {
		fmt.Fprint(w, pls.p, pls.l, ": ", pls.s, "\n")
	}
}

type plss struct {
	p, l string
	ss   []string
}

func (plss plss) Format(w fmt.State, verb rune) {
	if len(plss.ss) > 0 {
		s := strings.Join(plss.ss, " ")
		fmt.Fprint(w, plss.p, plss.l, ": ", s, "\n")
	}
}
