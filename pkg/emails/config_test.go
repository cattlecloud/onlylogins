// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package emails

import (
	"testing"

	"github.com/shoenig/test/must"
)

func TestConfig_Empty(t *testing.T) {
	t.Parallel()

	t.Run("nil", func(t *testing.T) {
		c := (*Config)(nil)
		must.True(t, c.Empty())
	})

	t.Run("set", func(t *testing.T) {
		c := &Config{Outbound: "mail.example.com"}
		must.False(t, c.Empty())
	})
}
