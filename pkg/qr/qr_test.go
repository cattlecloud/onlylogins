// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package qr

import (
	"strings"
	"testing"

	"github.com/shoenig/test/must"
)

func TestSVG(t *testing.T) {
	t.Parallel()

	svg := New("otpauth://totp/OnlyLogins:alice?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ")

	must.StrHasPrefix(t, "<svg", svg)
	must.StrHasSuffix(t, "</svg>", svg)
	must.StrContains(t, svg, "<rect")
	must.StrContains(t, svg, `aria-label="QR code"`)
}

func TestSVG_InvalidInput(t *testing.T) {
	t.Parallel()

	// exceeds capacity
	svg := New(strings.Repeat("x", 5000))
	must.Eq(t, "<svg></svg>", svg)
}
