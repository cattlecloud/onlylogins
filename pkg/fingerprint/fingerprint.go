// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// Package fingerprint produces the hashes and cookie values used to recognize
// previous client devices across logins.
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
func Hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// New returns a random fingerprint suitable for storing in a browser cookie.
// It is CookieLength random bytes encoded as base64.
func New() string {
	b := make([]byte, CookieLength)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// if crypto/rand is not working we may as well stop the process
		panic("fingerprint: unable to read from crypto/rand")
	}
	return base64.StdEncoding.EncodeToString(b)
}
