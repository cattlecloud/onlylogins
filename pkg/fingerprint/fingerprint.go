// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// Package fingerprint produces the hashes and cookie values used to recognize
// client devices across logins.
package fingerprint

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
)

// CookieLength is the number of random bytes underlying a device cookie.
const CookieLength = 32

// Hash returns the sha256 digest of s. It is used to store both the device
// cookie and the coarse client fingerprint without retaining their plaintext.
//
// The cookie input is high-entropy, so a plain digest is sufficient; the
// fingerprint input is deliberately low-entropy, but its source material (the
// raw user agent) is already stored verbatim in the logins table, so keyed
// hashing would not add meaningful privacy here.
func Hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// NewCookie returns a fresh, random device cookie value suitable for storage
// in a browser cookie. It is CookieLength random bytes encoded as base64.
func NewCookie() string {
	raw := make([]byte, CookieLength)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		// if crypto/rand is not working we may as well stop the process
		panic("fingerprint: unable to read from crypto/rand")
	}
	return base64.StdEncoding.EncodeToString(raw)
}
