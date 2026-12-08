// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package onepassword

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/shoenig/test/must"
)

// zipWith builds a ZIP archive in memory from the given entry names and
// contents, returning its bytes as a string.
func zipWith(t *testing.T, entries map[string]string) string {
	t.Helper()

	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)

	for name, content := range entries {
		entry, err := writer.Create(name)
		must.NoError(t, err)
		_, err = entry.Write([]byte(content))
		must.NoError(t, err)
	}
	must.NoError(t, writer.Close())

	return buf.String()
}

func TestDecode_HappyPath(t *testing.T) {
	t.Parallel()

	data := zipWith(t, map[string]string{
		"export.data": `{"accounts":[{"vaults":[{"attrs":{"name":"Work"},"items":[{"categoryUuid":"001","overview":{"title":"github"}}]}]}]}`,
	})

	export, err := Decode(strings.NewReader(data))
	must.NoError(t, err)

	must.SliceLen(t, 1, export.Accounts)
	must.SliceLen(t, 1, export.Accounts[0].Vaults)
	must.Eq(t, "Work", export.Accounts[0].Vaults[0].Attrs.Name)
	must.SliceLen(t, 1, export.Accounts[0].Vaults[0].Items)
	must.Eq(t, "github", export.Accounts[0].Vaults[0].Items[0].Overview.Title)
}

func TestDecode_EmptyFile(t *testing.T) {
	t.Parallel()

	_, err := Decode(strings.NewReader(""))
	must.Error(t, err)
}

func TestDecode_NotAZip(t *testing.T) {
	t.Parallel()

	_, err := Decode(strings.NewReader("this is not a zip archive"))
	must.Error(t, err)
	must.StrContains(t, err.Error(), "not a 1PUX archive")
}

func TestDecode_MissingExportData(t *testing.T) {
	t.Parallel()

	data := zipWith(t, map[string]string{
		"export.attributes": `{"version":3}`,
	})

	_, err := Decode(strings.NewReader(data))
	must.Error(t, err)
	must.StrContains(t, err.Error(), "export.data not found")
}

func TestDecode_MalformedJSON(t *testing.T) {
	t.Parallel()

	data := zipWith(t, map[string]string{
		"export.data": "not [[ valid json {{{",
	})

	_, err := Decode(strings.NewReader(data))
	must.Error(t, err)
	must.StrContains(t, err.Error(), "unable to decode export.data")
}
