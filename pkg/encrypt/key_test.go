// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package encrypt

import (
	"testing"

	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

func TestKey(t *testing.T) {
	t.Parallel()

	a := Key()
	b := Key()

	must.Eq(t, 32, a.Len())
	must.NotEq(t, a.Unveil(), b.Unveil())
}

func TestWrapUnwrap(t *testing.T) {
	t.Parallel()

	cypher := New(conceal.NewBytes(make([]byte, 32)))
	key := Key()

	wrapped, err := Wrap(key, cypher)
	must.NoError(t, err)

	unwrapped, err := Unwrap(wrapped, cypher)
	must.NoError(t, err)

	must.Eq(t, key.Unveil(), unwrapped.Unveil())
}

func TestUnwrap_Tampered(t *testing.T) {
	t.Parallel()

	cypher := New(conceal.NewBytes(make([]byte, 32)))
	key := Key()

	wrapped, err := Wrap(key, cypher)
	must.NoError(t, err)

	raw := wrapped.Unveil()
	raw[len(raw)-1] ^= 0xff

	_, err = Unwrap(conceal.NewBytes(raw), cypher)
	must.Error(t, err)
}
