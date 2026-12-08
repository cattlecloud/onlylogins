// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package onepassword

import (
	"encoding/json"
	"strings"

	"cattlecloud.net/onlylogins/pkg/migrations"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"github.com/hashicorp/go-set/v3"
)

// Skipped counts the 1Password features that OnlyLogins does not support and
// therefore were not migrated.
type Skipped struct {
	Cards           int // category "002"
	Identities      int // category "004"
	Documents       int // category "006" (file attachments)
	OtherItems      int // remaining unsupported categories
	TOTP            int // one-time password fields
	PasswordHistory int // previously used passwords
	Archived        int // items with state "archived"
	Items           int // items that produced no usable document
}

// Total reports the number of skipped features across all categories.
func (s *Skipped) Total() int {
	return s.Cards + s.Identities + s.Documents + s.OtherItems +
		s.TOTP + s.PasswordHistory + s.Archived + s.Items
}

// Convert maps a decoded 1PUX export into the OnlyLogins export shape,
// reporting the unsupported features that were skipped along the way.
//
// Each vault becomes a folder; items are converted according to their
// category. Archived items are skipped.
func Convert(e *Export) (*sitecontent.ExportEverything, *Skipped) {
	skip := new(Skipped)

	ee := &sitecontent.ExportEverything{
		Folders: []*sitecontent.ExportFolder{},
	}

	folders := make(map[string]*sitecontent.ExportFolder)

	ensure := func(label string) *sitecontent.ExportFolder {
		if folder, ok := folders[label]; ok {
			return folder
		}
		folder := &sitecontent.ExportFolder{
			Name:      label,
			Documents: []*sitecontent.ExportDocument{},
		}
		folders[label] = folder
		ee.Folders = append(ee.Folders, folder)
		return folder
	}

	for _, account := range e.Accounts {
		for _, vault := range account.Vaults {
			for _, item := range vault.Items {
				if item.State == "archived" {
					skip.Archived++
					continue
				}

				document := convertItem(item, skip)
				if document == nil {
					continue
				}
				if !sitecontent.ValidateName(document.Name) || isEmpty(document) {
					skip.Items++
					continue
				}

				folder := ensure(folderLabel(vault.Attrs.Name))
				folder.Documents = append(folder.Documents, document)
			}
		}
	}

	return ee, skip
}

// convertItem maps a single 1Password item to an OnlyLogins document, or
// returns nil when the item is of an unsupported category (which is counted).
func convertItem(item Item, skip *Skipped) *sitecontent.ExportDocument {
	switch item.CategoryUUID {
	case "001", "005": // Login and Password
		return convertLogin(item, skip)
	case "003": // Secure Note
		return convertSecureNote(item)
	case "002":
		skip.Cards++
		return nil
	case "004":
		skip.Identities++
		return nil
	case "006":
		skip.Documents++
		return nil
	default:
		skip.OtherItems++
		return nil
	}
}

func convertLogin(item Item, skip *Skipped) *sitecontent.ExportDocument {
	document := &sitecontent.ExportDocument{Name: item.Overview.Title}

	document.Weblinks = append(document.Weblinks, weblinks(item.Overview)...)

	for _, field := range item.Details.LoginFields {
		switch field.Designation {
		case "username":
			if field.Value != "" {
				document.Usernames = append(document.Usernames, field.Value)
			}
		case "password":
			if field.Value != "" {
				document.Passwords = append(document.Passwords, field.Value)
			}
		default:
			if isOneTimePassword(field.Name) {
				skip.TOTP++
				continue
			}
			if field.Name != "" && field.Value != "" {
				document.Keyvals = append(document.Keyvals, [2]string{field.Name, field.Value})
			}
		}
	}

	for _, section := range item.Details.Sections {
		for _, field := range section.Fields {
			if field.Title == "" {
				continue
			}
			if isOneTimePassword(field.Title) || isOneTimePassword(field.ID) {
				skip.TOTP++
				continue
			}
			value := fieldString(field.Value)
			if value == "" {
				continue
			}
			document.Keyvals = append(document.Keyvals, [2]string{field.Title, value})
		}
	}

	if item.Details.NotesPlain != "" {
		document.Note = item.Details.NotesPlain
	}

	skip.PasswordHistory += len(item.Details.PasswordHistory)

	return document
}

func convertSecureNote(item Item) *sitecontent.ExportDocument {
	document := &sitecontent.ExportDocument{Name: item.Overview.Title}
	if item.Details.NotesPlain != "" {
		document.Note = item.Details.NotesPlain
	}
	return document
}

// weblinks gathers the URLs of an item, de-duplicating the primary overview
// URL against the overview URLs list.
func weblinks(overview Overview) []string {
	seen := set.New[string](0)
	var urls []string

	add := func(url string) {
		url = strings.TrimSpace(url)
		if url == "" {
			return
		}
		if seen.Insert(url) {
			urls = append(urls, url)
		}
	}

	add(overview.URL)
	for _, u := range overview.URLs {
		add(u.URL)
	}
	return urls
}

// fieldString extracts a plaintext value from a 1PUX section field, whose
// value is either a JSON string or an object wrapping the string (for example
// {"concealed": "12345"} or {"string": "value"}).
func fieldString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}

	for _, key := range []string{"concealed", "string", "value"} {
		if v, ok := obj[key]; ok {
			var str string
			if err := json.Unmarshal(v, &str); err == nil {
				return str
			}
		}
	}
	return ""
}

// isOneTimePassword reports whether a field name or title refers to a TOTP
// one-time password secret.
func isOneTimePassword(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "one-time password") ||
		strings.Contains(lower, "one time password") ||
		strings.Contains(lower, "totp") ||
		strings.Contains(lower, "otp")
}

// folderLabel converts a 1Password vault name into an OnlyLogins folder label,
// falling back to the default folder when the name cannot be converted.
func folderLabel(name string) string {
	if label, ok := migrations.SanitizeFolder(name); ok {
		return label
	}
	return DefaultFolder
}

// isEmpty reports whether a converted document holds no values at all.
func isEmpty(document *sitecontent.ExportDocument) bool {
	return len(document.Weblinks) == 0 &&
		len(document.Usernames) == 0 &&
		len(document.Passwords) == 0 &&
		len(document.Keyvals) == 0 &&
		document.Note == ""
}
