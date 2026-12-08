// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package lastpass

import (
	"testing"

	"github.com/shoenig/test/must"
)

func TestConvert_LoginFullMapping(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{
			URL:      "https://github.com",
			Username: "shoenig",
			Password: "s3cret!",
			TOTP:     "JBSWY3DPEHPK3PXP",
			Extra:    "remember the milk",
			Name:     "github",
			Grouping: "Work",
			Fav:      "1",
		},
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	folder := ee.Folders[0]
	must.Eq(t, "Work", folder.Name)
	must.SliceLen(t, 1, folder.Documents)

	doc := folder.Documents[0]
	must.Eq(t, "github", doc.Name)
	must.Eq(t, []string{"https://github.com"}, doc.Weblinks)
	must.Eq(t, []string{"shoenig"}, doc.Usernames)
	must.Eq(t, []string{"s3cret!"}, doc.Passwords)
	must.Eq(t, "remember the milk", doc.Note)
	must.Eq(t, [][2]string{{"totp", "JBSWY3DPEHPK3PXP"}}, doc.Keyvals)
}

func TestConvert_LoginMinimal(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Name: "github", Username: "shoenig", Password: "s3cret!"},
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, DefaultFolder, ee.Folders[0].Name)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, "github", doc.Name)
	must.SliceLen(t, 0, doc.Weblinks)
	must.SliceLen(t, 0, doc.Keyvals)
	must.Eq(t, "", doc.Note)
}

func TestConvert_SecureNote(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{URL: secureNoteURL, Name: "wifi", Extra: "the password is on the router"},
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, DefaultFolder, ee.Folders[0].Name)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, "wifi", doc.Name)
	must.Eq(t, "the password is on the router", doc.Note)
	must.SliceLen(t, 0, doc.Weblinks)
	must.SliceLen(t, 0, doc.Usernames)
	must.SliceLen(t, 0, doc.Passwords)
}

func TestConvert_StructuredNotes(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{URL: secureNoteURL, Name: "visa", Extra: "NoteType:Credit Card\nNumber:1234"},
		{URL: secureNoteURL, Name: "home", Extra: "NoteType:Address\nCity:Springfield"},
		{URL: secureNoteURL, Name: "bank", Extra: "NoteType:Bank Account\nRouting Number:123"},
		{URL: secureNoteURL, Name: "passport", Extra: "NoteType:Passport\nNumber:456"},
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{
		Cards:      1,
		Identities: 1,
		OtherNotes: 2,
	}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestConvert_NestedGroupingUsesLastSegment(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Name: "github", Username: "u", Password: "p", Grouping: `Personal\Banking`},
		{Name: "gitlab", Username: "u", Password: "p", Grouping: `Work\Banking`},
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, "Banking", ee.Folders[0].Name)
	must.SliceLen(t, 2, ee.Folders[0].Documents)
}

func TestConvert_InvalidGroupingFallsBackToDefault(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Name: "github", Username: "u", Password: "p", Grouping: `!!!`},
		{Name: "gitlab", Username: "u", Password: "p", Grouping: `\`},
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, DefaultFolder, ee.Folders[0].Name)
	must.SliceLen(t, 2, ee.Folders[0].Documents)
}

func TestConvert_InvalidAndEmptyItems(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Name: "!!!"},                        // name produces no slug
		{Name: "empty"},                      // no values at all
		{URL: secureNoteURL, Name: "nobody"}, // secure note with no note
	}

	ee, skipped := Convert(rows)

	must.Eq(t, &Skipped{Items: 3}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestNoteType(t *testing.T) {
	t.Parallel()

	cases := []struct {
		extra    string
		expected string
	}{
		{extra: "NoteType:Credit Card\nNumber:1234", expected: "Credit Card"},
		{extra: "NoteType:Address\nCity:X", expected: "Address"},
		{extra: "NoteType:Bank Account\nx:y", expected: "Bank Account"},
		{extra: "just some text", expected: ""},
		{extra: "NoteType", expected: ""},
		{extra: "", expected: ""},
		{extra: "note type:card", expected: ""},
	}

	for _, tc := range cases {
		must.Eq(t, tc.expected, noteType(tc.extra), must.Sprintf("extra %q", tc.extra))
	}
}

func TestFolderLabel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		grouping string
		expected string
	}{
		{grouping: "Work", expected: "Work"},
		{grouping: `Personal\Banking`, expected: "Banking"},
		{grouping: `A\B\C`, expected: "C"},
		{grouping: `A\`, expected: "A"},
		{grouping: "", expected: DefaultFolder},
		{grouping: `\`, expected: DefaultFolder},
		{grouping: "  ", expected: DefaultFolder},
		{grouping: "Work Items", expected: "Work-Items"},
	}

	for _, tc := range cases {
		must.Eq(t, tc.expected, folderLabel(tc.grouping), must.Sprintf("grouping %q", tc.grouping))
	}
}

func TestConvert_EmptyRows(t *testing.T) {
	t.Parallel()

	ee, skipped := Convert(nil)

	must.Eq(t, &Skipped{}, skipped)
	must.NotNil(t, ee)
	must.SliceLen(t, 0, ee.Folders)
}
