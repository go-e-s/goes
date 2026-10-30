// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package main

import (
	"github.com/platinasystems/goes/v2/pkg/goes"
	vpn_registry "github.com/platinasystems/goes/v2/pkg/vpn/vpn-registry"
)

func main() { goes.Perform(vpn_registry.Feature) }
