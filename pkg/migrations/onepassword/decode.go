// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package onepassword

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"

	"github.com/shoenig/ignore"
)

// Decode reads a 1Password Unencrypted Export (1PUX) and returns its decoded
// contents. A 1PUX file is a ZIP archive whose export.data entry holds the
// JSON representation of the exported data.
func Decode(r io.Reader) (*Export, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("empty file")
	}

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("not a 1PUX archive: %w", err)
	}

	for _, file := range reader.File {
		if path.Base(file.Name) != "export.data" {
			continue
		}

		rc, oerr := file.Open()
		if oerr != nil {
			return nil, oerr
		}
		defer ignore.Close(rc)

		var export Export
		if derr := json.NewDecoder(rc).Decode(&export); derr != nil {
			return nil, fmt.Errorf("unable to decode export.data: %w", derr)
		}
		return &export, nil
	}

	return nil, errors.New("export.data not found in archive")
}
