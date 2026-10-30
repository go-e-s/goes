// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xnet

import (
	"fmt"
	"testing"
)

func TestByteOrderUint64(t *testing.T) {
	var got uint64
	samples := []uint64{
		0x0000000000000000,
		0x0123456789abcdef,
		0xfedcba9876543210,
		0xffffffffffffffff,
		0xaaaaaaaaaaaaaaaa,
	}
	b := make([]byte, len(samples)*8)
	for _, want := range samples {
		t.Run(fmt.Sprintf("%#x", want), func(t *testing.T) {
			if r, err := ByteOrderAppend(b[:0], want); err != nil {
				t.Error(err)
			} else if _, err = ByteOrderRemove(r, &got); err != nil {
				t.Error(err)
			} else if got != want {
				t.Errorf("%#x != %#x", got, want)
			}
		})
	}
	b = b[:0]
}

func TestBinaryStruct(t *testing.T) {
	var got, want struct {
		U16 uint16
		_   uint16
		U32 uint32
		_   uint32
		U64 uint64
	}
	want.U16 = 0x0123
	want.U32 = 0x456789ab
	want.U64 = 0xcdef0123
	b := make([]byte, 2+2+4+4+8)
	if ne, err := ByteOrderEncode(b, want); err != nil {
		t.Error(err)
	} else if nd, err := ByteOrderDecode(b[:ne], &got); err != nil {
		t.Error(err)
	} else if nd != ne {
		t.Error(nd, "!=", ne)
	} else if got.U16 != want.U16 {
		t.Error(got.U16, "!=", want.U16)
	} else if got.U32 != want.U32 {
		t.Error(got.U32, "!=", want.U32)
	} else if got.U64 != want.U64 {
		t.Error(got.U64, "!=", want.U64)
	}
}
