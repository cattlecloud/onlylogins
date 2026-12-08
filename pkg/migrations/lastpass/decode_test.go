// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package lastpass

import (
	"strings"
	"testing"

	"github.com/shoenig/test/must"
)

func TestDecode_FullColumns(t *testing.T) {
	t.Parallel()

	input := `url,username,password,totp,extra,name,grouping,fav
https://github.com,shoenig,s3cret!,JBSWY3DPEHPK3PXP,remember the milk,github,Work,1
`

	rows, err := Decode(strings.NewReader(input))
	must.NoError(t, err)

	must.Eq(t, []Row{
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
	}, rows)
}

func TestDecode_NoTotpColumn(t *testing.T) {
	t.Parallel()

	input := `url,username,password,extra,name,grouping,fav
https://github.com,shoenig,s3cret!,remember the milk,github,Work,0
`

	rows, err := Decode(strings.NewReader(input))
	must.NoError(t, err)

	must.Eq(t, []Row{
		{
			URL:      "https://github.com",
			Username: "shoenig",
			Password: "s3cret!",
			Extra:    "remember the milk",
			Name:     "github",
			Grouping: "Work",
			Fav:      "0",
		},
	}, rows)
}

func TestDecode_QuotedMultilineField(t *testing.T) {
	t.Parallel()

	input := "url,username,password,totp,extra,name,grouping,fav\n" +
		"http://sn,,,,\"NoteType:Credit Card\nNumber:1234\nSecurity Code:999\",visa,,0\n"

	rows, err := Decode(strings.NewReader(input))
	must.NoError(t, err)

	must.SliceLen(t, 1, rows)
	must.Eq(t, "visa", rows[0].Name)
	must.Eq(t, "NoteType:Credit Card\nNumber:1234\nSecurity Code:999", rows[0].Extra)
}

func TestDecode_QuotedComma(t *testing.T) {
	t.Parallel()

	input := `url,username,password,totp,extra,name,grouping,fav
https://example.com,"doe,john",s3cret!,,,example,Work,0
`

	rows, err := Decode(strings.NewReader(input))
	must.NoError(t, err)

	must.SliceLen(t, 1, rows)
	must.Eq(t, "doe,john", rows[0].Username)
}

func TestDecode_IgnoresBlankLines(t *testing.T) {
	t.Parallel()

	input := `url,username,password,totp,extra,name,grouping,fav
https://example.com,john,s3cret!,,,example,Work,0

`

	rows, err := Decode(strings.NewReader(input))
	must.NoError(t, err)
	must.SliceLen(t, 1, rows)
}

func TestDecode_MissingRequiredColumn(t *testing.T) {
	t.Parallel()

	// the "extra" column is required but absent from this header
	input := `url,username,password,name,grouping,fav
https://example.com,john,s3cret!,example,Work,0
`

	_, err := Decode(strings.NewReader(input))
	must.Error(t, err)
	must.StrContains(t, err.Error(), "extra")
}

func TestDecode_EmptyFile(t *testing.T) {
	t.Parallel()

	_, err := Decode(strings.NewReader(""))
	must.Error(t, err)
}
