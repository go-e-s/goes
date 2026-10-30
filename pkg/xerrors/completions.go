// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xerrors

import (
	"errors"
	"fmt"
)

var ErrCompletions = errors.New("completions")

func IsCompletions(err error) bool {
	return errors.Is(err, ErrCompletions)
}

type Completions []string

func (c Completions) Error() string {
	return fmt.Sprint(c)
}

func (c Completions) Format(w fmt.State, verb rune) {
	for i, s := range c {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprint(w, s)
	}
}

func (Completions) Unwrap() error {
	return ErrCompletions
}
