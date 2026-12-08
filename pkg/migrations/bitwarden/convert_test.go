// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package bitwarden

import (
	"testing"

	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"github.com/shoenig/test/must"
)

func TestConvert_LoginFullMapping(t *testing.T) {
	t.Parallel()

	export := &Export{
		Folders: []Folder{{ID: "f1", Name: "Work Items"}},
		Items: []Item{
			{
				Type:     1,
				FolderID: "f1",
				Name:     "github",
				Notes:    "remember the milk",
				Login: &Login{
					URIs:     []URI{{URI: "https://github.com"}, {URI: "https://gist.github.com"}},
					Username: "shoenig",
					Password: "s3cret!",
					TOTP:     "JBSWY3DPEHPK3PXP",
				},
				Fields: []Field{
					{Type: 0, Name: "recovery", Value: "backup-code"},
					{Type: 1, Name: "pin", Value: "1234"},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	folder := ee.Folders[0]
	must.Eq(t, "Work-Items", folder.Name)
	must.SliceLen(t, 1, folder.Documents)

	doc := folder.Documents[0]
	must.Eq(t, "github", doc.Name)
	must.SliceLen(t, 2, doc.Weblinks)
	must.Eq(t, "https://github.com", doc.Weblinks[0])
	must.Eq(t, "https://gist.github.com", doc.Weblinks[1])
	must.Eq(t, []string{"shoenig"}, doc.Usernames)
	must.Eq(t, []string{"s3cret!"}, doc.Passwords)
	must.Eq(t, "remember the milk", doc.Note)
	must.Eq(t, [][2]string{
		{"totp", "JBSWY3DPEHPK3PXP"},
		{"recovery", "backup-code"},
		{"pin", "1234"},
	}, doc.Keyvals)
}

func TestConvert_SecureNote(t *testing.T) {
	t.Parallel()

	export := &Export{
		Items: []Item{
			{Type: 2, Name: "wifi", Notes: "the password is on the router"},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, DefaultFolder, ee.Folders[0].Name)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, "wifi", doc.Name)
	must.Eq(t, "the password is on the router", doc.Note)
}

func TestConvert_UnsupportedItemTypes(t *testing.T) {
	t.Parallel()

	export := &Export{
		Items: []Item{
			{Type: 3, Name: "visa"},
			{Type: 4, Name: "identity"},
			{Type: 99, Name: "mystery"},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{
		Cards:        1,
		Identities:   1,
		UnknownTypes: 1,
	}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestConvert_SkippedFeatures(t *testing.T) {
	t.Parallel()

	export := &Export{
		Items: []Item{
			{
				Type: 1,
				Name: "github",
				Login: &Login{
					Username: "shoenig",
					Password: "s3cret!",
					Fido2Credentials: []Fido2Credential{
						{CredentialID: "a"},
						{CredentialID: "b"},
					},
				},
				Fields: []Field{
					{Type: 0, Name: "recovery", Value: "code"},
					{Type: 2, Name: "checked", Value: "true"},
					{Type: 3, Name: "linked", Value: "other"},
				},
				PasswordHistory: []PasswordHistory{
					{Password: "old1"},
					{Password: "old2"},
					{Password: "old3"},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{
		Fido2:           2,
		PasswordHistory: 3,
		BooleanFields:   1,
		LinkedFields:    1,
	}, skipped)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, [][2]string{{"recovery", "code"}}, doc.Keyvals)
}

func TestConvert_UnfiledItemsUseDefaultFolder(t *testing.T) {
	t.Parallel()

	export := &Export{
		Folders: []Folder{{ID: "f1", Name: "Work"}},
		Items: []Item{
			{Type: 1, Name: "filed", FolderID: "f1", Login: &Login{Username: "u", Password: "p"}},
			{Type: 1, Name: "unfiled", Login: &Login{Username: "u2", Password: "p2"}},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 2, ee.Folders)

	byName := make(map[string]*sitecontent.ExportFolder, len(ee.Folders))
	for _, folder := range ee.Folders {
		byName[folder.Name] = folder
	}

	must.SliceLen(t, 1, byName["Work"].Documents)
	must.SliceLen(t, 1, byName[DefaultFolder].Documents)
}

func TestConvert_InvalidFolderName(t *testing.T) {
	t.Parallel()

	export := &Export{
		Folders: []Folder{{ID: "f1", Name: "!!!"}},
		Items: []Item{
			{Type: 1, Name: "github", FolderID: "f1", Login: &Login{Username: "u", Password: "p"}},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{Folders: 1}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, DefaultFolder, ee.Folders[0].Name)
}

func TestConvert_InvalidAndEmptyItems(t *testing.T) {
	t.Parallel()

	export := &Export{
		Items: []Item{
			{Type: 1, Name: "!!!"},                    // name produces no slug
			{Type: 1, Name: "empty", Login: &Login{}}, // no values at all
			{Type: 2, Name: "empty note"},             // secure note with no note
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{Items: 3}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestSanitizeFolder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		expected string
		ok       bool
	}{
		{name: "Work Items", expected: "Work-Items", ok: true},
		{name: "  spaced  out  ", expected: "spaced-out", ok: true},
		{name: "Café", expected: "Café", ok: true},
		{name: "no change", expected: "no-change", ok: true},
		{name: "a-b-c", expected: "a-b-c", ok: true},
		{name: "123", expected: "123", ok: true},
		{name: "!!!", ok: false},
		{name: "工作", ok: false}, // non-Latin script slugifies to empty
		{name: "", ok: false},
	}

	for _, tc := range cases {
		label, ok := sanitizeFolder(tc.name)
		must.Eq(t, tc.ok, ok, must.Sprintf("case %q", tc.name))
		if tc.ok {
			must.Eq(t, tc.expected, label, must.Sprintf("case %q", tc.name))
		}
	}
}
