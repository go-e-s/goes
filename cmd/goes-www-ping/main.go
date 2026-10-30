// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// This provides a HTTP echo server and ping tool.
package main

import (
	"github.com/platinasystems/goes/v2/pkg/goes"
	www_ping "github.com/platinasystems/goes/v2/pkg/net-tool/www-ping"
)

func main() { goes.Perform(www_ping.Feature) }
