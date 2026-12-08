// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package migrations

import (
	"testing"

	"github.com/shoenig/test/must"
)

func TestSanitizeFolder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		expected string
		ok       bool
	}{
		{name: "Work Items", expected: "Work-Items", ok: true},
		{name: "  spaced  out  ", expected: "spaced-out", ok: true},
		{name: "Café", expected: "Café", ok: true},
		{name: "no change", expected: "no-change", ok: true},
		{name: "a-b-c", expected: "a-b-c", ok: true},
		{name: "123", expected: "123", ok: true},
		{name: "!!!", ok: false},
		{name: "工作", ok: false}, // non-Latin script slugifies to empty
		{name: "", ok: false},
	}

	for _, tc := range cases {
		label, ok := SanitizeFolder(tc.name)
		must.Eq(t, tc.ok, ok, must.Sprintf("case %q", tc.name))
		if tc.ok {
			must.Eq(t, tc.expected, label, must.Sprintf("case %q", tc.name))
		}
	}
}
