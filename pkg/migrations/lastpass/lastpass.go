// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package lastpass

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Row is a single entry from a LastPass CSV export.
type Row struct {
	URL      string
	Username string
	Password string
	TOTP     string
	Extra    string
	Name     string
	Grouping string
	Fav      string
}

// requiredColumns are the header names that every LastPass export must carry.
// The totp and fav columns are optional; fav is always present in practice but
// totp is absent from older exports.
var requiredColumns = []string{"url", "username", "password", "extra", "name", "grouping"}

// Decode reads a LastPass CSV export and returns its rows. The first line is
// the column header and columns are matched by name, so both the older
// 7-column layout (without totp) and the newer 8-column layout (with totp) are
// accepted.
func Decode(r io.Reader) ([]Row, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1 // rows may differ in column count

	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("empty file")
	}

	columns := headerColumns(records[0])
	if err := require(columns); err != nil {
		return nil, err
	}

	rows := make([]Row, 0, len(records)-1)
	for _, record := range records[1:] {
		if isBlank(record) {
			continue
		}
		rows = append(rows, Row{
			URL:      field(record, columns, "url"),
			Username: field(record, columns, "username"),
			Password: field(record, columns, "password"),
			TOTP:     field(record, columns, "totp"),
			Extra:    field(record, columns, "extra"),
			Name:     field(record, columns, "name"),
			Grouping: field(record, columns, "grouping"),
			Fav:      field(record, columns, "fav"),
		})
	}
	return rows, nil
}

// headerColumns maps lowercased header names to their column index.
func headerColumns(header []string) map[string]int {
	columns := make(map[string]int, len(header))
	for i, name := range header {
		columns[strings.ToLower(strings.TrimSpace(name))] = i
	}
	return columns
}

// require reports an error when any required column is absent from the header.
func require(columns map[string]int) error {
	var missing []string
	for _, name := range requiredColumns {
		if _, ok := columns[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing column(s): %s", strings.Join(missing, ", "))
	}
	return nil
}

// field returns the value of the named column from a record, or "" when the
// column is absent or the record is too short.
func field(record []string, columns map[string]int, name string) string {
	index, ok := columns[name]
	if !ok || index < 0 || index >= len(record) {
		return ""
	}
	return record[index]
}

// isBlank reports whether every field in a record is empty, as produced by
// trailing blank lines in the export.
func isBlank(record []string) bool {
	for _, f := range record {
		if f != "" {
			return false
		}
	}
	return true
}
