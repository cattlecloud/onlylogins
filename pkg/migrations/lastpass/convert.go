// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package lastpass

import (
	"strings"

	"cattlecloud.net/onlylogins/pkg/migrations"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
)

// DefaultFolder is the label used for LastPass entries that do not belong to a
// grouping, or whose grouping cannot be converted into a valid OnlyLogins
// folder label.
const DefaultFolder = "LastPass"

// totpKey is the key name used to store a login's TOTP secret as a key/value
// pair, since OnlyLogins has no dedicated TOTP field.
const totpKey = "totp"

// secureNoteURL is the URL LastPass uses to mark a secure note.
const secureNoteURL = "http://sn"

// Skipped counts the LastPass features that OnlyLogins does not support and
// therefore were not migrated.
type Skipped struct {
	Cards      int // structured "Credit Card" secure notes
	Identities int // structured "Address" secure notes
	OtherNotes int // other structured secure notes (bank account, passport, etc.)
	Items      int // rows that produced no usable document
}

// Total reports the number of skipped features across all categories.
func (s *Skipped) Total() int {
	return s.Cards + s.Identities + s.OtherNotes + s.Items
}

// Convert maps a decoded LastPass CSV export into the OnlyLogins export shape,
// reporting the unsupported features that were skipped along the way.
func Convert(rows []Row) (*sitecontent.ExportEverything, *Skipped) {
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

	for _, row := range rows {
		document := convertRow(row, skip)
		if document == nil {
			continue
		}
		if !sitecontent.ValidateName(document.Name) || isEmpty(document) {
			skip.Items++
			continue
		}

		folder := ensure(folderLabel(row.Grouping))
		folder.Documents = append(folder.Documents, document)
	}

	return ee, skip
}

// convertRow maps a single LastPass row to an OnlyLogins document, or returns
// nil when the row is an unsupported type (which is counted).
func convertRow(row Row, skip *Skipped) *sitecontent.ExportDocument {
	if row.URL == secureNoteURL {
		return convertSecureNote(row, skip)
	}
	return convertLogin(row)
}

func convertLogin(row Row) *sitecontent.ExportDocument {
	document := &sitecontent.ExportDocument{Name: row.Name}

	if row.URL != "" {
		document.Weblinks = append(document.Weblinks, row.URL)
	}
	if row.Username != "" {
		document.Usernames = append(document.Usernames, row.Username)
	}
	if row.Password != "" {
		document.Passwords = append(document.Passwords, row.Password)
	}
	if row.TOTP != "" {
		document.Keyvals = append(document.Keyvals, [2]string{totpKey, row.TOTP})
	}
	if row.Extra != "" {
		document.Note = row.Extra
	}

	return document
}

func convertSecureNote(row Row, skip *Skipped) *sitecontent.ExportDocument {
	switch noteType(row.Extra) {
	case "":
		return &sitecontent.ExportDocument{Name: row.Name, Note: row.Extra}
	case "Credit Card":
		skip.Cards++
		return nil
	case "Address":
		skip.Identities++
		return nil
	default:
		skip.OtherNotes++
		return nil
	}
}

// noteType reports the structured secure-note type encoded in the leading
// "NoteType:" line of a LastPass secure note's extra field, or "" for a
// generic (free-form) secure note.
func noteType(extra string) string {
	line, _, _ := strings.Cut(extra, "\n")
	kind, value, ok := strings.Cut(line, ":")
	if !ok || kind != "NoteType" {
		return ""
	}
	return strings.TrimSpace(value)
}

// folderLabel converts a LastPass grouping path into a single OnlyLogins
// folder label, using the last path segment and falling back to the default
// folder when no usable segment remains.
func folderLabel(grouping string) string {
	parts := strings.Split(grouping, `\`)
	for i := len(parts) - 1; i >= 0; i-- {
		segment := strings.TrimSpace(parts[i])
		if segment == "" {
			continue
		}
		if label, ok := migrations.SanitizeFolder(segment); ok {
			return label
		}
		return DefaultFolder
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
