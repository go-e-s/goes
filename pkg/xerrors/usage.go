// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xerrors

import (
	"errors"
	"fmt"
	"strings"
)

var ErrUsage = errors.New("usage")

func IsUsage(err error) bool {
	return errors.Is(err, ErrUsage)
}

type UsageErr []any

func (err UsageErr) Error() string {
	return fmt.Sprint(err)
}

func (err UsageErr) Format(w fmt.State, verb rune) {
	if len(err) == 0 {
		return
	}
	if s, ok := err[0].(string); ok {
		err[0] = strings.TrimLeft(s, " \t\n")
	}
	fmt.Fprint(w, err...)
}

func (UsageErr) Unwrap() error {
	return ErrUsage
}
