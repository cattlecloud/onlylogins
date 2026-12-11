// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// Package tokens provides a small in-process, single-use token store with
// expiring entries. It backs transient server-side state that must survive a
// browser round trip (for example the gap between the two steps of a two-factor
// login) without requiring an external cache.
package tokens

import (
	"crypto/rand"
	"encoding/base64"
	"io"
	"sync"
	"time"

	"github.com/shoenig/go-conceal"
	"github.com/shoenig/lang"
)

// Store is an in-process token store. Each token maps to a single value and
// expires after a fixed TTL. Entries are never persisted outside the process,
// so a restart invalidates them.
type Store[T any] struct {
	now func() time.Time
	ttl time.Duration

	lock  *sync.Mutex
	items map[string]item[T]
}

type item[T any] struct {
	value  T
	expiry time.Time
}

// New returns a Store whose entries live for ttl.
func New[T any](ttl time.Duration) *Store[T] {
	return &Store[T]{
		now:   time.Now,
		ttl:   ttl,
		lock:  new(sync.Mutex),
		items: make(map[string]item[T]),
	}
}

// Put stores value and returns a random token used to retrieve it.
func (s *Store[T]) Put(value T) *conceal.Text {
	token := newToken()

	s.lock.Lock()
	defer s.lock.Unlock()

	s.sweep()
	s.items[token.Unveil()] = item[T]{value: value, expiry: s.now().Add(s.ttl)}

	return token
}

// Get returns the value stored under token, consuming the entry so it cannot be
// retrieved again. It returns false when the token is unknown or expired.
func (s *Store[T]) Get(token *conceal.Text) (T, bool) {
	s.lock.Lock()
	defer s.lock.Unlock()

	entry, ok := s.items[token.Unveil()]
	if !ok {
		var zero T
		return zero, false
	}
	delete(s.items, token.Unveil())

	if s.now().After(entry.expiry) {
		var zero T
		return zero, false
	}

	return entry.value, true
}

// Peek returns the value stored under token without consuming it. It returns
// false when the token is unknown or expired.
func (s *Store[T]) Peek(token *conceal.Text) (T, bool) {
	s.lock.Lock()
	defer s.lock.Unlock()

	entry, ok := s.items[token.Unveil()]
	if !ok {
		var zero T
		return zero, false
	}

	if s.now().After(entry.expiry) {
		delete(s.items, token.Unveil())
		var zero T
		return zero, false
	}

	return entry.value, true
}

// Delete removes the entry stored under token, if any.
func (s *Store[T]) Delete(token *conceal.Text) {
	lang.Critical(s.lock, func() {
		delete(s.items, token.Unveil())
	})
}

// sweep removes expired entries. Callers must hold s.mu.
func (s *Store[T]) sweep() {
	now := s.now()
	for token, entry := range s.items {
		if now.After(entry.expiry) {
			delete(s.items, token)
		}
	}
}

// newToken returns a random URL-safe token.
func newToken() *conceal.Text {
	b := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// if crypto/rand is not working we may as well stop the process
		panic("tokens: unable to read from crypto/rand")
	}
	return conceal.New(base64.RawURLEncoding.EncodeToString(b))
}
