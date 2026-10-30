// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_recipt

import (
	"net/netip"

	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
)

type Guest struct {
	Id     vpn_id.Id
	Prefix netip.Prefix

	ExchangePrecedence []string
}

func NewGuest() *Guest {
	return new(Guest)
}
