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

//go:embed newdevice.html newdevice.txt
var newDeviceFS embed.FS

const newDeviceSubject = "New device sign-in to OnlyLogins"

var (
	newDeviceHTMLTemplate = htmltemplate.Must(htmltemplate.ParseFS(newDeviceFS, "newdevice.html"))
	newDeviceTextTemplate = texttemplate.Must(texttemplate.ParseFS(newDeviceFS, "newdevice.txt"))
)

// newDeviceData carries the fields rendered into the new-device notification.
type newDeviceData struct {
	BaseURL     string
	Description string
	When        string
}

// NewDevice creates an HTML+Text fallback email notifying a user that a login
// occurred from a device never seen before.
func (c *Composer) NewDevice(to, description string, when time.Time) libemail.Message {
	data := newDeviceData{
		BaseURL:     c.BaseURL,
		Description: description,
		When:        when.Format("Jan 2, 2006 at 3:04 PM MST"),
	}
	return &libemail.HTMLEmail{
		To:       []string{to},
		From:     c.From,
		ReplyTo:  c.ReplyTo,
		Subject:  newDeviceSubject,
		HtmlBody: render(newDeviceHTMLTemplate, data),
		TextBody: render(newDeviceTextTemplate, data),
	}
}
