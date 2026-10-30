// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xos

import (
	"os"
	"unicode/utf8"
)

// Run the returned func within [sync.WaitGroup.Go] to
// force last newline termination on close, e.g.
//
//	var wg sync.WaitGroup
//
//	f, err := NewLineTerminator(&os.Stdout)
//	if err != nil {
//		panic(err)
//	}
//	defer os.Stdout.Close()
//	wg.Go(f)
//	...
//	wg.Wait()
func NewlineTerminator(pstd **os.File) (func(), error) {
	piper, pipew, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	std := *pstd
	*pstd = pipew
	return func() {
		var neednl bool
		b := make([]byte, 4096)
		for {
			n, err := piper.Read(b)
			if err != nil {
				break
			}
			r, _ := utf8.DecodeLastRune(b[:n])
			neednl = r != '\n'
			std.Write(b[:n])
		}
		if neednl {
			std.Write([]byte{'\n'})
		}
		*pstd = std
	}, nil
}
