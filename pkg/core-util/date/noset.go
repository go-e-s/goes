// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build windows || plan9 || aix || solaris

package date

import (
	"fmt"
	"runtime"
	"time"
)

func set(time.Time) error {
	return fmt.Errorf("can't set time on %s", runtime.GOOS)
}
