// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package users

import (
	"testing"

	"github.com/shoenig/test/must"
)

func TestStanding_Moderator(t *testing.T) {
	t.Parallel()

	t.Run("admin", func(t *testing.T) {
		must.True(t, Admin.Moderator())
	})

	t.Run("moderator", func(t *testing.T) {
		must.True(t, Moderator.Moderator())
	})

	t.Run("normal", func(t *testing.T) {
		must.False(t, Normal.Moderator())
	})

	t.Run("banned", func(t *testing.T) {
		must.False(t, Banned.Moderator())
	})

	t.Run("sentinel", func(t *testing.T) {
		must.False(t, Sentinel.Moderator())
	})
}
