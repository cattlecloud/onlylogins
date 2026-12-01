// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package codes

import (
	"crypto/rand"
	"math/big"
)

// Code is a short random identifier encoded in Crockford base32, stored and
// displayed as four groups of four characters separated by dashes, e.g.
// 3FQW-92K7-MXPR-5TZC.
type Code string

// alphabet is the Crockford base32 alphabet, which omits the ambiguous
// characters I, L, O, and U.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// chars is the number of random characters in a Code. 16 characters drawn from
// a 32-character alphabet provide 80 bits of entropy.
const chars = 16

// New generates a random Code.
func New() Code {
	size := big.NewInt(int64(len(alphabet)))
	b := make([]byte, chars)
	for i := range b {
		n, err := rand.Int(rand.Reader, size)
		if err != nil {
			// if crypto/rand is not working we may as well stop the process
			panic("codes: unable to read from crypto/rand")
		}
		b[i] = alphabet[n.Int64()]
	}
	return Code(string(b[0:4]) + "-" +
		string(b[4:8]) + "-" +
		string(b[8:12]) + "-" +
		string(b[12:16]))
}

// String returns Code as a string.
func (c Code) String() string {
	return string(c)
}
