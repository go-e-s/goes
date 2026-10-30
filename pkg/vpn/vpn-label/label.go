// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_label

import (
	"encoding/binary"

	vpn_id "github.com/platinasystems/goes/v2/pkg/vpn/vpn-id"
)

const Size = 2 * vpn_id.Size

var Self []byte

func Make(from, to vpn_id.Id) []byte {
	lbl := make([]byte, Size)
	binary.BigEndian.PutUint32(lbl, uint32(from))
	binary.BigEndian.PutUint32(lbl[vpn_id.Size:], uint32(to))
	return lbl
}

func Relabel(buf []byte, local, remote vpn_id.Id) {
	i := len(buf) - vpn_id.Size
	binary.BigEndian.PutUint32(buf[i:], uint32(remote))
	i -= vpn_id.Size
	binary.BigEndian.PutUint32(buf[i:], uint32(local))
}

func Scan(buf []byte) (to, from vpn_id.Id) {
	i := len(buf) - vpn_id.Size
	to = vpn_id.Id(binary.BigEndian.Uint32(buf[i:]))
	i -= vpn_id.Size
	from = vpn_id.Id(binary.BigEndian.Uint32(buf[i:]))
	return
}

func Trunc(buf []byte) []byte {
	return buf[:len(buf)-Size]
}
