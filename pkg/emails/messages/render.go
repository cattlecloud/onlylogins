// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"bytes"
	"fmt"
	"io"
)

// executor is satisfied by both html/template and text/template
type executor interface {
	Execute(io.Writer, any) error
}

// render executes t with data and returns the resulting string
//
// our templates are static and the data is under our control
func render(t executor, data any) string {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		panic(fmt.Sprintf("messages: unable to render email template: %v", err))
	}
	return buf.String()
}
