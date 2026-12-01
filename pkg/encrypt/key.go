// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package encrypt

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"

	"github.com/shoenig/go-conceal"
)

// Key generates a random key suitable for use as a vault key.
func Key() *conceal.Bytes {
	key := make([]byte, keyLength)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		// if crypto/rand is not working we may as well stop the process
		panic("encrypt: unable to read from crypto/rand")
	}
	return conceal.NewBytes(key)
}

// Wrap encrypts key under the given cypher, returning the ciphertext. The key
// is base64-encoded first so it can flow through the string-oriented Cypher.
func Wrap(key *conceal.Bytes, with Cypher) (*conceal.Bytes, error) {
	encoded := base64.StdEncoding.EncodeToString(key.Unveil())
	return with.Encrypt(conceal.New(encoded))
}

// Unwrap decrypts blob under the given cypher and returns the recovered key.
func Unwrap(blob *conceal.Bytes, with Cypher) (*conceal.Bytes, error) {
	plain, err := with.Decrypt(blob)
	if err != nil {
		return nil, fmt.Errorf("unable to unwrap key: %w", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(plain.Unveil())
	if err != nil {
		return nil, fmt.Errorf("unable to decode key: %w", err)
	}

	return conceal.NewBytes(decoded), nil
}
