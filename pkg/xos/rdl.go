// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xos

import (
	"io"
	"os"
)

// Run the returned func within [sync.WaitGroup.Go] to
// redirect output to system logger until close, e.g.
//
//	var wg sync.WaitGroup
//
//	f, err := RedirectLog(&os.Stdout)
//	if err != nil {
//		panic(err)
//	}
//	defer os.Stdout.Close()
//	wg.Go(f)
//	...
//	wg.Wait()
func RedirectLog(pstd **os.File) (func(), error) {
	piper, pipew, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	var wc io.WriteCloser
	if pstd == &os.Stdout {
		wc, err = OpenNoticeLog()
	} else {
		wc, err = OpenErrorLog()
	}
	if err != nil {
		return nil, err
	}
	std := *pstd
	*pstd = pipew
	return func() {
		defer wc.Close()
		b := make([]byte, 4096)
		for {
			n, err := piper.Read(b)
			if err != nil {
				break
			}
			wc.Write(b[:n])
		}
		*pstd = std
	}, nil
}
