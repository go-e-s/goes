// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_id

import (
	"fmt"
	"strconv"
	"strings"
)

type Id uint32

const (
	Size = 4

	Bits = Size * 8

	VersionBit = Bits - 4
	IndexMask  = (1 << VersionBit) - 1

	Invalid Id = 1<<Bits - 1

	NextVersion = 1 << VersionBit
)

var Me Id

func Make(i int, v uint8) Id {
	return Id(i) | Id(v)<<VersionBit
}

func Parse(s string) (Id, error) {
	u, err := strconv.ParseUint(strings.TrimSpace(s), 0, 32)
	return Id(u), err
}

func (id Id) Index() int {
	return int(id & IndexMask)
}

func (id Id) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatUint(uint64(id), 10)), nil
}

func (id *Id) Revise() {
	*id += NextVersion
}

func (id Id) String() string {
	return fmt.Sprint(id.Index(), ".", id.Version())
}

func (p *Id) UnmarshalJSON(data []byte) error {
	u, err := strconv.ParseUint(string(data), 10, 32)
	if err == nil {
		*p = Id(u)
	}
	return err
}

func (id Id) Version() uint8 {
	return uint8(id >> VersionBit)
}
