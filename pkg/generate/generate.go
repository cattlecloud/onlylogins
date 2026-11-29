// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package generate

import (
	"crypto/rand"
	"math"
	"math/big"

	"cattlecloud.net/onlylogins/pkg/entropy"
	"github.com/hashicorp/go-set/v3"
	"github.com/shoenig/go-conceal"
)

const (
	// LengthMinimum is the smallest password that may be generated.
	LengthMinimum = 8

	// LengthMaximum is the largest password that may be generated.
	LengthMaximum = 128
)

type Options struct {
	// Length is the number of characters to produce to compose password.
	Length int

	// Charsets are the sets of characters to choose the password from.
	Charsets []Charset

	// Exclude indicates ambiguous characters will not be used in password.
	Exclude bool
}

type Result struct {
	// Secret is the generated random password.
	Secret *conceal.Text

	// Length is the size of the generated password.
	Length int

	// Bits is a measure of the randomness of the generated password.
	Bits float64

	// Strength is a human readable description of password strength.
	Strength Strength
}

func Generate(opts *Options) *Result {
	alphabet := set.New[rune](26)

	// combine runes from chosen charsets
	for _, cs := range opts.Charsets {
		switch cs {
		case CharsetLower:
			alphabet.InsertSet(lower)
		case CharsetUpper:
			alphabet.InsertSet(upper)
		case CharsetDigits:
			alphabet.InsertSet(digits)
		case CharsetSymbols:
			alphabet.InsertSet(symbols)
		}
	}

	// optionally delete ambiguous characters
	if opts.Exclude {
		s := alphabet.Difference(exclude)
		alphabet = s.(*set.Set[rune])
	}

	characters := alphabet.Slice()

	// clamp the requested length to the supported range
	length := min(max(opts.Length, LengthMinimum), LengthMaximum)

	// draw uniformly from characters using crypto/rand (no modulo bias)
	runes := make([]rune, length)
	alphabetSize := big.NewInt(int64(len(characters)))
	for i := range runes {
		n, err := rand.Int(rand.Reader, alphabetSize)
		if err != nil {
			// if crypto/rand is not working we may as well stop the process
			panic("generate: unable to read from crypto/rand")
		}
		runes[i] = characters[n.Int64()]
	}

	// calculate entropy capacity
	bits := entropy.Capacity(len(characters), length)

	return &Result{
		Secret:   conceal.New(string(runes)),
		Length:   length,
		Bits:     bits,
		Strength: strength(int(math.Round(bits))),
	}
}

// Strength is a human readable description of password strength.
type Strength string

const (
	// Weak passwords are trivially guessed.
	Weak Strength = "weak"

	// Fair passwords resist casual guessing, but not dedicated hardware
	Fair Strength = "fair"

	// Good passwords are suitable for most purposes.
	Good Strength = "good"

	// Strong resists sustained offline attacks with dedicated hardware.
	Strong Strength = "strong"
)

func strength(bits int) Strength {
	switch {
	case bits < 50:
		return Weak
	case bits < 80:
		return Fair
	case bits < 120:
		return Good
	default:
		return Strong
	}
}
