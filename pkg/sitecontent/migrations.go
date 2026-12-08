// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package sitecontent

// Migration describes a supported external source from which a user's data
// may be migrated into OnlyLogins.
//
// Path is the location of the migration's own page, and Action is the label of
// the link that leads there.
type Migration struct {
	Name        string
	Description string
	Path        string
	Action      string
}

// Migrations is the list of supported migration sources offered on the
// migrations page.
//
// Each migration has a page of its own; adding one means adding an entry here
// along with the page and handler that implement it.
func Migrations() []Migration {
	return []Migration{
		{
			Name:        "Bitwarden",
			Description: "Migrate logins and secure notes from an unencrypted Bitwarden JSON export into OnlyLogins documents.",
			Path:        "/tools/migrate/bitwarden",
			Action:      "Migrate from Bitwarden",
		},
		{
			Name:        "LastPass",
			Description: "Migrate logins and secure notes from a LastPass CSV export into OnlyLogins documents.",
			Path:        "/tools/migrate/lastpass",
			Action:      "Migrate from LastPass",
		},
		{
			Name:        "1Password",
			Description: "Migrate logins, secure notes, and passwords from a 1Password 1PUX export into OnlyLogins documents.",
			Path:        "/tools/migrate/1password",
			Action:      "Migrate from 1Password",
		},
	}
}
