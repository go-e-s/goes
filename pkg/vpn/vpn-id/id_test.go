// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_id

import (
	"encoding/json"
	"testing"
)

func verify[T int | uint8](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Error(got, "!=", want)
	}
}

func TestId(t *testing.T) {
	id0 := Id(0)
	id1 := Id(1)
	verify(t, id0.Index(), 0)
	verify(t, id1.Index(), 1)
	verify(t, id0.Version(), 0)
	verify(t, id1.Version(), 0)
	t.Log("id0:", id0)
	t.Log("id1:", id1)
	id0.Revise()
	id1.Revise()
	verify(t, id0.Index(), 0)
	verify(t, id1.Index(), 1)
	verify(t, id0.Version(), 1)
	verify(t, id1.Version(), 1)
	t.Log("id0:", id0)
	t.Log("id1:", id1)
	data0, err := json.Marshal(id0)
	if err != nil {
		t.Fatal(err)
	}
	data1, err := json.Marshal(id1)
	if err != nil {
		t.Fatal(err)
	}

	var new0, new1 Id
	if err = json.Unmarshal(data0, &new0); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data1, &new1); err != nil {
		t.Fatal(err)
	}
	verify(t, new0.Index(), 0)
	verify(t, new1.Index(), 1)
	verify(t, new0.Version(), 1)
	verify(t, new1.Version(), 1)
	t.Log("new0:", new0)
	t.Log("new1:", new1)
}
