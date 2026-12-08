// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package onepassword

import "encoding/json"

// DefaultFolder is the label used for 1Password items whose vault name cannot
// be converted into a valid OnlyLogins folder label.
const DefaultFolder = "1Password"

// Export is the root of a 1Password Unencrypted Export (1PUX). The 1PUX file
// itself is a ZIP archive; its export.data entry decodes into this shape.
type Export struct {
	Accounts []Account `json:"accounts"`
}

// Account is a single 1Password account within an export. Each account holds
// one or more vaults.
type Account struct {
	Vaults []Vault `json:"vaults"`
}

// Vault is a 1Password vault and the items it contains. Items are nested
// under their vault, so the vault provides the folder for every item in it.
type Vault struct {
	Attrs VaultAttrs `json:"attrs"`
	Items []Item     `json:"items"`
}

// VaultAttrs holds the identifying metadata for a vault.
type VaultAttrs struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// Item is a single entry in a vault. CategoryUUID indicates the item type;
// State is "active" or "archived".
type Item struct {
	UUID         string   `json:"uuid"`
	CategoryUUID string   `json:"categoryUuid"`
	State        string   `json:"state"`
	Overview     Overview `json:"overview"`
	Details      Details  `json:"details"`
}

// Overview holds the summary fields displayed in a list of items.
type Overview struct {
	Title string   `json:"title"`
	URL   string   `json:"url,omitempty"`
	URLs  []URL    `json:"urls,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

// URL is a single website associated with an item.
type URL struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Details holds the full contents of an item beyond its overview.
type Details struct {
	LoginFields     []LoginField    `json:"loginFields"`
	NotesPlain      string          `json:"notesPlain,omitempty"`
	Sections        []Section       `json:"sections"`
	PasswordHistory []PasswordEntry `json:"passwordHistory"`
}

// LoginField is a saved web form field. Designation is "username" or
// "password" for the two fields that carry the item's credentials.
type LoginField struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	FieldType   string `json:"fieldType"`
	Designation string `json:"designation"`
}

// Section is a named group of custom fields.
type Section struct {
	Title  string         `json:"title"`
	Name   string         `json:"name"`
	Fields []SectionField `json:"fields"`
}

// SectionField is a single custom field. Value is polymorphic: it may be a
// JSON string or an object wrapping the string (e.g. {"concealed": "..."}),
// so it is kept raw and unwrapped by fieldString.
type SectionField struct {
	Title string          `json:"title"`
	ID    string          `json:"id"`
	Value json.RawMessage `json:"value"`
}

// PasswordEntry is a previously used password for an item.
type PasswordEntry struct {
	Value string `json:"value"`
	Time  int64  `json:"time"`
}
