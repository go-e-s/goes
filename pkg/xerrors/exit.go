// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xerrors

import (
	"errors"
	"fmt"
	"strconv"
)

type ExitError struct {
	code int
	err  error
}

func NewExitError(code int, err error) ExitError {
	return ExitError{code, err}
}

func (x ExitError) Error() (s string) {
	if x.err != nil {
		s = x.err.Error()
	}
	return
}

func (x ExitError) Unwrap() error {
	return x.err
}

// Returns the code and error of the wrapped [ExitError];
// otherwise (-1, nil).
func UnwrappedExitError(err error) (int, error) {
	for ; err != nil; err = errors.Unwrap(err) {
		if ee, ok := err.(ExitError); ok {
			return ee.code, ee.err
		}
	}
	return -1, nil
}

type ExitCode int

func (xc ExitCode) Error() string { return fmt.Sprint("exit ", int(xc)) }

type ReturnCode int

func (r ReturnCode) Error() string { return fmt.Sprint("return ", int(r)) }

type Status interface{ ExitCode | ReturnCode }

// Returns the parsed decimal status, if valid, or -1.
func ParseStatus[T Status](s string) T {
	if n, err := strconv.ParseUint(s, 10, 32); err == nil {
		return T(n)
	}
	return T(-1)
}

// Returns (<value>, true) of unwrapped status;
// otherwise (0, false).
func UnwrappedStatus[T Status](err error) (code int, ok bool) {
	var status T
	for ; err != nil; err = errors.Unwrap(err) {
		if status, ok = err.(T); ok {
			code = int(status)
			break
		}
	}
	return
}

var (
	ParseExitCode       = ParseStatus[ExitCode]
	ParseReturnCode     = ParseStatus[ReturnCode]
	UnwrappedExitCode   = UnwrappedStatus[ExitCode]
	UnwrappedReturnCode = UnwrappedStatus[ReturnCode]
)
