// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package tokens

import (
	"testing"
	"time"

	"github.com/shoenig/test/must"
)

func TestStore_GetConsumes(t *testing.T) {
	t.Parallel()

	s := New[int](time.Minute)

	token := s.Put(42)

	got, ok := s.Get(token)
	must.True(t, ok)
	must.Eq(t, 42, got)

	// a second Get must not succeed
	_, ok = s.Get(token)
	must.False(t, ok)
}

func TestStore_PeekDoesNotConsume(t *testing.T) {
	t.Parallel()

	s := New[int](time.Minute)

	token := s.Put(42)

	got, ok := s.Peek(token)
	must.True(t, ok)
	must.Eq(t, 42, got)

	got, ok = s.Get(token)
	must.True(t, ok)
	must.Eq(t, 42, got)
}

func TestStore_Expiry(t *testing.T) {
	t.Parallel()

	s := New[int](time.Millisecond)
	s.now = func() time.Time { return time.Unix(0, 0) }

	token := s.Put(42)

	// before expiry
	_, ok := s.Peek(token)
	must.True(t, ok)

	// advance past the TTL
	s.now = func() time.Time { return time.Unix(10, 0) }

	_, ok = s.Get(token)
	must.False(t, ok)
}

func TestStore_Delete(t *testing.T) {
	t.Parallel()

	s := New[int](time.Minute)

	token := s.Put(42)
	s.Delete(token)

	_, ok := s.Get(token)
	must.False(t, ok)
}

func TestStore_TokensAreUnique(t *testing.T) {
	t.Parallel()

	s := New[int](time.Minute)

	a := s.Put(1)
	b := s.Put(2)
	must.False(t, a.Equal(b))
}
