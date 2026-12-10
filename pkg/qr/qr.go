// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// Package qr renders QR codes as inline SVG for embedding in HTML.
package qr

import (
	"fmt"
	"strings"

	"github.com/yeqown/go-qrcode/v2"
)

// New creates an <svg> HTML element of a QR code encoding content.
//
// Emits only <svg> and <rect> elements, so it can be trusted.
func New(content string) string {
	const nocode = `<svg></svg>`

	code, err := qrcode.New(content)
	if err != nil {
		return nocode
	}

	w := new(writer)
	if err := code.Save(w); err != nil {
		return nocode
	}

	return w.String()
}

type writer struct {
	builder strings.Builder
}

const (
	// cell is the rendered size, in pixels, of each QR module.
	cell = 4

	// margin is the quiet zone around the QR code, in modules.
	margin = 4
)

// Write renders mat into the builder as a sequence of <rect> elements.
func (w *writer) Write(mat qrcode.Matrix) error {
	bitmap := mat.Bitmap()
	size := len(bitmap)
	dim := (size + 2*margin) * cell

	fmt.Fprintf(&w.builder,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="QR code">`,
		dim, dim, dim, dim,
	)
	w.builder.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)

	for y := range size {
		for x := range size {
			if !bitmap[y][x] {
				continue
			}
			px := (x + margin) * cell
			py := (y + margin) * cell
			fmt.Fprintf(
				&w.builder,
				`<rect x="%d" y="%d" width="%d" height="%d" fill="#000000"/>`,
				px, py, cell, cell,
			)
		}
	}

	_, _ = w.builder.WriteString(`</svg>`)
	return nil
}

// Close is a no-op; the writer holds no resources.
func (w *writer) Close() error {
	return nil
}

// String returns the accumulated SVG document.
func (w *writer) String() string {
	return w.builder.String()
}
