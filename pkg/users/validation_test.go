// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package users

import (
	"strings"
	"testing"

	"github.com/shoenig/test/must"
)

func TestAllowUsername(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"ascii letters", "alice", true},
		{"unicode accent", "José", true},
		{"decomposed accent", "Jose\u0301", true},
		{"unicode cjk", "山田", true},
		{"period", "alice.smith", true},
		{"underscore and dash", "a_b-c", true},
		{"digits", "alice2", true},
		{"at sign", "alice@gmail", true},
		{"two characters", "ab", true},
		{"forty seven characters", strings.Repeat("a", 47), true},

		{"forbidden admin", "admin", false},
		{"forbidden admin mixed case", "AdmIn", false},
		{"forbidden mod", "mod", false},
		{"forbidden owner", "owner", false},

		{"empty", "", false},
		{"single character", "a", false},
		{"forty eight characters", strings.Repeat("a", 48), false},
		{"space", "alice smith", false},
		{"tab", "alice\t", false},
		{"newline", "alice\n", false},
		{"zero width space", "ali\u200bce", false},
		{"plus", "alice+1", false},
		{"equals", "alice=1", false},
		{"dollar", "alice$", false},
		{"emoji", "🚀", false},
		{"emoji mixed", "alice🚀", false},
		{"emoji heart", "❤️", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok := AllowUsername(tc.in)
			must.Eq(t, tc.ok, ok)
		})
	}
}

func TestValidateEmail(t *testing.T) {
	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		must.NoError(t, ValidateEmail("alice@example.com"))
	})

	t.Run("too short", func(t *testing.T) {
		must.Error(t, ValidateEmail("a@"))
	})

	t.Run("missing at", func(t *testing.T) {
		must.Error(t, ValidateEmail("alice.example.com"))
	})

	t.Run("too long", func(t *testing.T) {
		long := strings.Repeat("a", 128)
		must.Error(t, ValidateEmail(long))
	})
}
