// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package users

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hashicorp/go-set/v3"
)

// AllowUsername returns whether s is an allowable username. A username must be
// between 2 and 47 characters and contain only letters, decimal digits, marks,
// and punctuation. Symbols (including emoji), whitespace, control characters,
// and invisible format characters are not allowed.
//
// Certain admin-related words are specifically forbidden.
func AllowUsername(s string) bool {
	if forbiddenUsernames.Contains(strings.ToLower(s)) {
		return false
	}

	n := utf8.RuneCountInString(s)
	if n < 2 || n >= 48 {
		return false
	}

	for _, r := range s {
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || unicode.IsPunct(r)
		if !ok {
			return false
		}
	}

	return true
}

var forbiddenUsernames = set.From([]string{
	"admin", "admins", "administrator", "administrators",
	"administration", "administrations",
	"mod", "mods", "moderator", "moderators", "moderation", "moderations",
	"webmaster", "webmasters",
	"owner", "owners",
})
