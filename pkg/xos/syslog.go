// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2024 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix && !darwin && !ios

package xos

import (
	"io"
	"log/syslog"
)

func OpenDebugLog() (io.WriteCloser, error) {
	return openDaemonPrority(syslog.LOG_DEBUG)
}

func OpenErrorLog() (io.WriteCloser, error) {
	return openDaemonPrority(syslog.LOG_ERR)
}

func OpenFaultLog() (io.WriteCloser, error) {
	return openDaemonPrority(syslog.LOG_CRIT)
}

func OpenInfoLog() (io.WriteCloser, error) {
	return openDaemonPrority(syslog.LOG_INFO)
}

func OpenNoticeLog() (io.WriteCloser, error) {
	return openDaemonPrority(syslog.LOG_NOTICE)
}

func openDaemonPrority(pri syslog.Priority) (io.WriteCloser, error) {
	return syslog.New(syslog.LOG_DAEMON|pri, "")
}
