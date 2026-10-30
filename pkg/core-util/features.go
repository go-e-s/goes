// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Package core-util contain [goes.Features] that mimic Unix coreutils.
package core_util

import (
	"github.com/platinasystems/goes/v2/pkg/core-util/cat"
	"github.com/platinasystems/goes/v2/pkg/core-util/chmod"
	"github.com/platinasystems/goes/v2/pkg/core-util/cp"
	"github.com/platinasystems/goes/v2/pkg/core-util/echo"
	"github.com/platinasystems/goes/v2/pkg/core-util/env"
	"github.com/platinasystems/goes/v2/pkg/core-util/hostname"
	"github.com/platinasystems/goes/v2/pkg/core-util/id"
	"github.com/platinasystems/goes/v2/pkg/core-util/kill"
	"github.com/platinasystems/goes/v2/pkg/core-util/ln"
	"github.com/platinasystems/goes/v2/pkg/core-util/ls"
	"github.com/platinasystems/goes/v2/pkg/core-util/mkdir"
	"github.com/platinasystems/goes/v2/pkg/core-util/mknod"
	"github.com/platinasystems/goes/v2/pkg/core-util/pwd"
	"github.com/platinasystems/goes/v2/pkg/core-util/rm"
	"github.com/platinasystems/goes/v2/pkg/core-util/sleep"
	"github.com/platinasystems/goes/v2/pkg/core-util/stty"
	"github.com/platinasystems/goes/v2/pkg/core-util/sync"
	"github.com/platinasystems/goes/v2/pkg/core-util/uptime"
	"github.com/platinasystems/goes/v2/pkg/goes"
)

func InstallFeatures() {
	goes.Features["cat"] = cat.Feature
	goes.Features["chmod"] = chmod.Feature
	goes.Features["cp"] = cp.Feature
	goes.Features["echo"] = echo.Feature
	goes.Features["env"] = env.Feature
	goes.Features["hostname"] = hostname.Feature
	goes.Features["id"] = id.Feature
	goes.Features["kill"] = kill.Feature
	goes.Features["ln"] = ln.Feature
	goes.Features["ls"] = ls.Feature
	goes.Features["mkdir"] = mkdir.Feature
	goes.Features["mknod"] = mknod.Feature
	goes.Features["pwd"] = pwd.Feature
	goes.Features["rm"] = rm.Feature
	goes.Features["sleep"] = sleep.Feature
	goes.Features["stty"] = stty.Feature
	goes.Features["sync"] = sync.Feature
	goes.Features["uptime"] = uptime.Feature
}
