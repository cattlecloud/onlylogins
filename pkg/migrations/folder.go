// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package migrations

import (
	"strings"
	"unicode"

	"cattlecloud.net/onlylogins/pkg/sitecontent"
)

// SanitizeFolder converts an external folder name into a valid OnlyLogins
// folder label. OnlyLogins folder labels allow Unicode letters, combining
// marks, ASCII digits, and dashes; spaces become dashes and any other
// characters are dropped. It reports false when the result would produce an
// empty slug and therefore cannot be used as a folder.
func SanitizeFolder(name string) (string, bool) {
	runes := make([]rune, 0, len(name))
	lastDash := false

	for _, r := range name {
		switch {
		case unicode.IsSpace(r) || r == '-':
			if !lastDash {
				runes = append(runes, '-')
				lastDash = true
			}
		case unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) || (r >= '0' && r <= '9'):
			runes = append(runes, r)
			lastDash = false
		}
		// any other character is dropped
	}

	label := strings.Trim(string(runes), "-")
	if sitecontent.Slugify(label) == "" {
		return "", false
	}
	return label, true
}
