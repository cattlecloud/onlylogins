// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package sitecontent

// Tool describes a one-off utility for working with the data of a user.
//
// Path is the location of the tool's own page, and Action is the label of
// the link that leads there.
type Tool struct {
	Name        string
	Description string
	Path        string
	Action      string
}

// Tools is the list of tools offered on the tools page.
//
// Each tool has a page of its own; adding one means adding an entry here
// along with the page and handler that implement it.
func Tools() []Tool {
	return []Tool{
		{
			Name:        "Generate",
			Description: "Use the generate tool to create a secure random password. Choose the password length, the character sets used, and detect the password strength.",
			Path:        "/tools/generate",
			Action:      "Generate a password",
		},
		{
			Name:        "Send",
			Description: "Use the send tool to create encrypted, self-destructing messages in a web link that you can send securely to any recipient. They can read the message exactly once and the message is destroyed.",
			Path:        "/tools/send",
			Action:      "Send a secret",
		},
		{
			Name:        "Export",
			Description: "Download a complete backup of your account. This includes your links, usernames, passwords, codes and notes. Store your downloaded backup file offline.",
			Path:        "/tools/export",
			Action:      "Export a backup",
		},
		{
			Name:        "Import",
			Description: "Restore a previously exported backup file into your account. Missing folders and documents are recreated, and you can optionally overwrite conflicts.",
			Path:        "/tools/import",
			Action:      "Import a backup",
		},
		{
			Name:        "Migrations",
			Description: "Move your data from another password manager into OnlyLogins. Migrate from Bitwarden or LastPass, and review what is supported for each source before you begin.",
			Path:        "/tools/migrate",
			Action:      "Migrate your data",
		},
	}
}
