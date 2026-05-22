//go:build unix

package kill

import "golang.org/x/sys/unix"

const DefaultSignal = unix.SIGTERM
const DefaultSignalName = "term"

type Signal = unix.Signal
