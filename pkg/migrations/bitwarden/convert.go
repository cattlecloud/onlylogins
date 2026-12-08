// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package bitwarden

import (
	"strings"
	"unicode"

	"cattlecloud.net/onlylogins/pkg/sitecontent"
)

// DefaultFolder is the label used for Bitwarden items that do not belong to a
// folder (Bitwarden's "No Folder"), or whose folder name cannot be converted
// into a valid OnlyLogins folder label.
const DefaultFolder = "Bitwarden"

// totpKey is the key name used to store a login's TOTP secret as a key/value
// pair, since OnlyLogins has no dedicated TOTP field.
const totpKey = "totp"

// Skipped counts the Bitwarden features that OnlyLogins does not support and
// therefore were not migrated.
type Skipped struct {
	Cards           int
	Identities      int
	UnknownTypes    int
	PasswordHistory int
	Fido2           int
	BooleanFields   int
	LinkedFields    int
	Items           int
	Folders         int
}

// Total reports the number of skipped features across all categories.
func (s *Skipped) Total() int {
	return s.Cards + s.Identities + s.UnknownTypes + s.PasswordHistory +
		s.Fido2 + s.BooleanFields + s.LinkedFields + s.Items + s.Folders
}

// Convert maps an unencrypted Bitwarden export into the OnlyLogins export
// shape, reporting the unsupported features that were skipped along the way.
//
// The caller is responsible for rejecting encrypted exports; Convert assumes
// the input has already been decoded from an unencrypted JSON file.
func Convert(e *Export) (*sitecontent.ExportEverything, *Skipped) {
	skip := new(Skipped)

	// map each Bitwarden folder ID to a sanitized OnlyLogins folder label
	labels := make(map[string]string, len(e.Folders))
	for _, folder := range e.Folders {
		label, ok := sanitizeFolder(folder.Name)
		if !ok {
			skip.Folders++
			continue
		}
		labels[folder.ID] = label
	}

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

	for _, item := range e.Items {
		document := convertItem(item, skip)
		if document == nil {
			continue
		}
		if !sitecontent.ValidateName(document.Name) || isEmpty(document) {
			skip.Items++
			continue
		}

		label := labels[item.FolderID]
		if label == "" {
			label = DefaultFolder
		}

		folder := ensure(label)
		folder.Documents = append(folder.Documents, document)
	}

	return ee, skip
}

// convertItem maps a single Bitwarden item to an OnlyLogins document, or
// returns nil when the item is of an unsupported type (which is counted).
func convertItem(item Item, skip *Skipped) *sitecontent.ExportDocument {
	switch item.Type {
	case 1:
		return convertLogin(item, skip)
	case 2:
		return convertSecureNote(item)
	case 3:
		skip.Cards++
		return nil
	case 4:
		skip.Identities++
		return nil
	default:
		skip.UnknownTypes++
		return nil
	}
}

func convertLogin(item Item, skip *Skipped) *sitecontent.ExportDocument {
	document := &sitecontent.ExportDocument{Name: item.Name}

	if item.Login != nil {
		for _, uri := range item.Login.URIs {
			if uri.URI != "" {
				document.Weblinks = append(document.Weblinks, uri.URI)
			}
		}
		if item.Login.Username != "" {
			document.Usernames = append(document.Usernames, item.Login.Username)
		}
		if item.Login.Password != "" {
			document.Passwords = append(document.Passwords, item.Login.Password)
		}
		if item.Login.TOTP != "" {
			document.Keyvals = append(document.Keyvals, [2]string{totpKey, item.Login.TOTP})
		}
		skip.Fido2 += len(item.Login.Fido2Credentials)
	}

	for _, field := range item.Fields {
		switch field.Type {
		case 0, 1: // text and hidden fields become key/value pairs
			if field.Name != "" {
				document.Keyvals = append(document.Keyvals, [2]string{field.Name, field.Value})
			}
		case 2:
			skip.BooleanFields++
		case 3:
			skip.LinkedFields++
		}
	}

	if item.Notes != "" {
		document.Note = item.Notes
	}

	skip.PasswordHistory += len(item.PasswordHistory)

	return document
}

func convertSecureNote(item Item) *sitecontent.ExportDocument {
	document := &sitecontent.ExportDocument{Name: item.Name}
	if item.Notes != "" {
		document.Note = item.Notes
	}
	return document
}

// isEmpty reports whether a converted document holds no values at all.
func isEmpty(document *sitecontent.ExportDocument) bool {
	return len(document.Weblinks) == 0 &&
		len(document.Usernames) == 0 &&
		len(document.Passwords) == 0 &&
		len(document.Keyvals) == 0 &&
		document.Note == ""
}

// sanitizeFolder converts a Bitwarden folder name into a valid OnlyLogins
// folder label. OnlyLogins folder labels allow Unicode letters, combining
// marks, ASCII digits, and dashes; spaces become dashes and any other
// characters are dropped. It reports false when the result would produce an
// empty slug and therefore cannot be used as a folder.
func sanitizeFolder(name string) (string, bool) {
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
