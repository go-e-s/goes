// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package xpiv

var Flags struct {
	IsEnabled bool `flag:"piv" usage:"Use self-signed certificate from Personal Identity Verification smart card."`

	SN uint `flag:"piv-sn" usage:"PIV serial number. (default 0 to select first)"`
}
