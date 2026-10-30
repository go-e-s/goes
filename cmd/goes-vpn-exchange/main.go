// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package main

import (
	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_exchange "github.com/platinasystems/goes/v2/pkg/vpn/vpn-exchange"
)

func main() { goes.Perform(vpn_exchange.Feature) }
