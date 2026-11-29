// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package generate

import (
	"github.com/hashicorp/go-set/v3"
)

// A Charset identifies groups of characters that are used to compose passwords.
type Charset string

const (
	// CharsetLower is the set of lowercase letters.
	CharsetLower Charset = "lower"

	// CharsetUpper is the set of uppercase letters.
	CharsetUpper Charset = "upper"

	// CharsetDigits is the set of decimal digits.
	CharsetDigits Charset = "digits"

	// CharsetSymbols is the set of punctuation and symbols.
	CharsetSymbols Charset = "symbols"
)

var (
	exclude = extract("0OoIl1")
	upper   = extract("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	lower   = extract("abcdefghijklmnopqrstuvwxyz")
	digits  = extract("0123456789")
	symbols = extract("+!@#$%^&*=?~")
)

func extract(alphabet string) set.Collection[rune] {
	runes := []rune(alphabet)
	s := set.New[rune](len(runes))
	s.InsertSlice(runes)
	return s
}
