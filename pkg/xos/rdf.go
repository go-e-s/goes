// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xos

import "os"

type RedirectFile uint8

const RedirectTrunc RedirectFile = 0
const (
	RedirectAppend RedirectFile = 1 << iota
	RedirectTee
)

// Run the returned func within [sync.WaitGroup.Go] to
// redirect output to file until close, e.g.
//
//	var wg sync.WaitGroup
//
//	f, err := RedirectTrunc.File(&os.Stdout, NAME)
//	if err != nil {
//		panic(err)
//	}
//	defer os.Stdout.Close()
//	wg.Go(f)
//	...
//	wg.Wait()
func (rd RedirectFile) File(pstd **os.File, fn string) (func(), error) {
	piper, pipew, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	oflags := os.O_RDWR | os.O_CREATE
	if (rd & RedirectAppend) != 0 {
		oflags |= os.O_APPEND
	} else {
		oflags |= os.O_TRUNC
	}
	f, err := os.OpenFile(fn, oflags, 0644)
	if err != nil {
		return nil, err
	}
	std := *pstd
	*pstd = pipew
	return func() {
		defer f.Close()
		b := make([]byte, 4096)
		for {
			n, err := piper.Read(b)
			if err != nil {
				break
			}
			f.Write(b[:n])
			if (rd & RedirectTee) != 0 {
				std.Write(b[:n])
			}
		}
		*pstd = std
	}, nil
}
