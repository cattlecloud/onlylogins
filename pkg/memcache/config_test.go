// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package memcache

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
		c := &Config{IdleConnections: 1}
		must.False(t, c.Empty())
	})
}
