// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package fingerprint

import (
	"encoding/base64"
	"testing"

	"github.com/shoenig/test/must"
)

func TestHash(t *testing.T) {
	t.Parallel()

	sum := Hash("chrome|mac os x|desktop")
	must.Eq(t, 32, len(sum))
	must.Eq(t, sum, Hash("chrome|mac os x|desktop"))
	must.NotEq(t, sum, Hash("safari|ios|phone"))
}

func TestNewCookie(t *testing.T) {
	t.Parallel()

	a := NewCookie()
	b := NewCookie()

	must.True(t, a != "")
	must.True(t, a != b)

	raw, err := base64.StdEncoding.DecodeString(a)
	must.NoError(t, err)
	must.Eq(t, CookieLength, len(raw))
}
