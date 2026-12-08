// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package onepassword

import (
	"encoding/json"
	"testing"

	"github.com/shoenig/test/must"
)

func TestConvert_LoginFullMapping(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "001",
								State:        "active",
								Overview: Overview{
									Title: "github",
									URL:   "https://github.com",
									URLs:  []URL{{URL: "https://github.com/login"}},
								},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "shoenig", Name: "username", Designation: "username"},
										{Value: "s3cret!", Name: "password", Designation: "password"},
									},
									Sections: []Section{
										{
											Title: "Security",
											Fields: []SectionField{
												{Title: "Recovery code", Value: json.RawMessage(`"ABC123"`)},
											},
										},
									},
									NotesPlain: "remember the milk",
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	folder := ee.Folders[0]
	must.Eq(t, "Work", folder.Name)
	must.SliceLen(t, 1, folder.Documents)

	doc := folder.Documents[0]
	must.Eq(t, "github", doc.Name)
	must.Eq(t, []string{"https://github.com", "https://github.com/login"}, doc.Weblinks)
	must.Eq(t, []string{"shoenig"}, doc.Usernames)
	must.Eq(t, []string{"s3cret!"}, doc.Passwords)
	must.Eq(t, [][2]string{{"Recovery code", "ABC123"}}, doc.Keyvals)
	must.Eq(t, "remember the milk", doc.Note)
}

func TestConvert_LoginMinimal(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "001",
								State:        "active",
								Overview:     Overview{Title: "github"},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "shoenig", Name: "username", Designation: "username"},
										{Value: "s3cret!", Name: "password", Designation: "password"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, "github", doc.Name)
	must.SliceLen(t, 0, doc.Weblinks)
	must.SliceLen(t, 0, doc.Keyvals)
	must.Eq(t, "", doc.Note)
}

func TestConvert_SecureNote(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "003",
								State:        "active",
								Overview:     Overview{Title: "wifi"},
								Details:      Details{NotesPlain: "the password is on the router"},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, "wifi", doc.Name)
	must.Eq(t, "the password is on the router", doc.Note)
	must.SliceLen(t, 0, doc.Weblinks)
	must.SliceLen(t, 0, doc.Usernames)
	must.SliceLen(t, 0, doc.Passwords)
}

func TestConvert_PasswordItem(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "005",
								State:        "active",
								Overview:     Overview{Title: "database"},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "s3cret!", Name: "password", Designation: "password"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	doc := ee.Folders[0].Documents[0]
	must.Eq(t, "database", doc.Name)
	must.Eq(t, []string{"s3cret!"}, doc.Passwords)
	must.SliceLen(t, 0, doc.Usernames)
}

func TestConvert_UnsupportedCategories(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{CategoryUUID: "002", State: "active", Overview: Overview{Title: "visa"}},
							{CategoryUUID: "004", State: "active", Overview: Overview{Title: "identity"}},
							{CategoryUUID: "006", State: "active", Overview: Overview{Title: "doc"}},
							{CategoryUUID: "099", State: "active", Overview: Overview{Title: "router"}},
							{CategoryUUID: "999", State: "active", Overview: Overview{Title: "unknown"}},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{
		Cards:      1,
		Identities: 1,
		Documents:  1,
		OtherItems: 2,
	}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestConvert_Archived(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "001",
								State:        "archived",
								Overview:     Overview{Title: "old"},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "shoenig", Name: "username", Designation: "username"},
										{Value: "s3cret!", Name: "password", Designation: "password"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{Archived: 1}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestConvert_InvalidVaultNameFallsBackToDefault(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "!!!"},
						Items: []Item{
							{
								CategoryUUID: "001",
								State:        "active",
								Overview:     Overview{Title: "github"},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "u", Name: "username", Designation: "username"},
										{Value: "p", Name: "password", Designation: "password"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	must.SliceLen(t, 1, ee.Folders)
	must.Eq(t, DefaultFolder, ee.Folders[0].Name)
	must.SliceLen(t, 1, ee.Folders[0].Documents)
}

func TestConvert_InvalidAndEmptyItems(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{CategoryUUID: "001", State: "active", Overview: Overview{Title: "!!!"}},
							{CategoryUUID: "001", State: "active", Overview: Overview{Title: "empty"}},
							{CategoryUUID: "003", State: "active", Overview: Overview{Title: "nobody"}},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{Items: 3}, skipped)
	must.SliceLen(t, 0, ee.Folders)
}

func TestConvert_TOTPAndPasswordHistory(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "001",
								State:        "active",
								Overview:     Overview{Title: "github"},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "shoenig", Name: "username", Designation: "username"},
										{Value: "s3cret!", Name: "password", Designation: "password"},
										{Value: "JBSWY3DPEHPK3PXP", Name: "one-time password"},
									},
									Sections: []Section{
										{
											Title: "Security",
											Fields: []SectionField{
												{Title: "One-Time Password", ID: "otp", Value: json.RawMessage(`"JBSWY3DPEHPK3PXP"`)},
											},
										},
									},
									PasswordHistory: []PasswordEntry{
										{Value: "old1"},
										{Value: "old2"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{TOTP: 2, PasswordHistory: 2}, skipped)
	must.SliceLen(t, 1, ee.Folders)

	doc := ee.Folders[0].Documents[0]
	must.SliceLen(t, 0, doc.Keyvals)
}

func TestConvert_SectionsToKeyvals(t *testing.T) {
	t.Parallel()

	export := &Export{
		Accounts: []Account{
			{
				Vaults: []Vault{
					{
						Attrs: VaultAttrs{Name: "Work"},
						Items: []Item{
							{
								CategoryUUID: "001",
								State:        "active",
								Overview:     Overview{Title: "github"},
								Details: Details{
									LoginFields: []LoginField{
										{Value: "u", Name: "username", Designation: "username"},
										{Value: "p", Name: "password", Designation: "password"},
									},
									Sections: []Section{
										{
											Title: "Security",
											Fields: []SectionField{
												{Title: "PIN", Value: json.RawMessage(`{"concealed":"1234"}`)},
												{Title: "Email", Value: json.RawMessage(`"a@b.com"`)},
												{Title: "Empty", Value: json.RawMessage(`""`)},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ee, skipped := Convert(export)

	must.Eq(t, &Skipped{}, skipped)
	doc := ee.Folders[0].Documents[0]
	must.Eq(t, [][2]string{{"PIN", "1234"}, {"Email", "a@b.com"}}, doc.Keyvals)
}

func TestConvert_EmptyExport(t *testing.T) {
	t.Parallel()

	ee, skipped := Convert(&Export{})

	must.Eq(t, &Skipped{}, skipped)
	must.NotNil(t, ee)
	must.SliceLen(t, 0, ee.Folders)
}

func TestWeblinks_Deduplicates(t *testing.T) {
	t.Parallel()

	overview := Overview{
		URL: "https://github.com",
		URLs: []URL{
			{URL: "https://github.com"},
			{URL: "https://github.com/login"},
			{URL: "   "},
		},
	}

	must.Eq(t, []string{"https://github.com", "https://github.com/login"}, weblinks(overview))
}

func TestWeblinks_Empty(t *testing.T) {
	t.Parallel()

	must.SliceLen(t, 0, weblinks(Overview{}))
	must.SliceLen(t, 0, weblinks(Overview{URL: "   "}))
}

func TestFieldString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw      json.RawMessage
		expected string
	}{
		{raw: json.RawMessage(`"plaintext"`), expected: "plaintext"},
		{raw: json.RawMessage(`{"concealed":"1234"}`), expected: "1234"},
		{raw: json.RawMessage(`{"string":"value"}`), expected: "value"},
		{raw: json.RawMessage(`{"value":"x"}`), expected: "x"},
		{raw: json.RawMessage(`123`), expected: ""},
		{raw: nil, expected: ""},
		{raw: json.RawMessage(`not json`), expected: ""},
	}

	for _, tc := range cases {
		must.Eq(t, tc.expected, fieldString(tc.raw))
	}
}

func TestIsOneTimePassword(t *testing.T) {
	t.Parallel()

	cases := []struct {
		input    string
		expected bool
	}{
		{input: "one-time password", expected: true},
		{input: "One-Time Password", expected: true},
		{input: "one time password", expected: true},
		{input: "TOTP", expected: true},
		{input: "otp", expected: true},
		{input: "username", expected: false},
		{input: "password", expected: false},
		{input: "", expected: false},
	}

	for _, tc := range cases {
		must.Eq(t, tc.expected, isOneTimePassword(tc.input), must.Sprintf("input %q", tc.input))
	}
}

func TestFolderLabel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		expected string
	}{
		{name: "Work", expected: "Work"},
		{name: "Work Items", expected: "Work-Items"},
		{name: "!!!", expected: DefaultFolder},
		{name: "", expected: DefaultFolder},
		{name: "  ", expected: DefaultFolder},
	}

	for _, tc := range cases {
		must.Eq(t, tc.expected, folderLabel(tc.name), must.Sprintf("name %q", tc.name))
	}
}
