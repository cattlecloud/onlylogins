// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package codes

import (
	"testing"

	"github.com/shoenig/test/must"
)

func TestNew(t *testing.T) {
	t.Parallel()

	a := New()
	b := New()

	// 16 characters plus 3 dashes
	must.Eq(t, 19, len(string(a)))
	must.NotEq(t, a, b)
}

func TestNew_Format(t *testing.T) {
	t.Parallel()

	for range 100 {
		c := string(New())
		must.Eq(t, 19, len(c))
		for i, r := range c {
			switch i {
			case 4, 9, 14:
				must.Eq(t, "-", string(r))
			default:
				must.StrContains(t, alphabet, string(r))
			}
		}
	}
}
