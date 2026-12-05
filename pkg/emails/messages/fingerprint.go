// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"
	"time"

	"oss.indeed.com/go/libemail"
)

//go:embed fingerprint.html fingerprint.txt
var fingerprintFS embed.FS

const newDeviceSubject = "New device sign-in to OnlyLogins"

var (
	fingerprintHTMLTemplate = htmltemplate.Must(htmltemplate.ParseFS(fingerprintFS, "fingerprint.html"))
	fingerprintTextTemplate = texttemplate.Must(texttemplate.ParseFS(fingerprintFS, "fingerprint.txt"))
)

// fingerprintInfo carries the fields rendered into the new-device notification
type fingerprintInfo struct {
	BaseURL     string
	Description string
	When        string
}

// NewDevice creates an HTML+Text fallback email notifying a user that a login
// occurred from a device never seen before.
func (c *Composer) NewDevice(to, description string, when time.Time) libemail.Message {
	info := fingerprintInfo{
		BaseURL:     c.BaseURL,
		Description: description,
		When:        when.Format("Jan 2, 2006 at 3:04 PM MST"),
	}
	return &libemail.HTMLEmail{
		To:       []string{to},
		From:     c.From,
		ReplyTo:  c.ReplyTo,
		Subject:  newDeviceSubject,
		HtmlBody: render(fingerprintHTMLTemplate, info),
		TextBody: render(fingerprintTextTemplate, info),
	}
}
