// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"

	"oss.indeed.com/go/libemail"
)

//go:embed signup.html signup.txt
var signupFS embed.FS

const signupSubject = "Welcome to OnlyLogins"

var (
	signupHTMLTemplate = htmltemplate.Must(htmltemplate.ParseFS(signupFS, "signup.html"))
	signupTextTemplate = texttemplate.Must(texttemplate.ParseFS(signupFS, "signup.txt"))
)

// Signup creates an HTML+Text fallback email for when a new user signs
// up for the OnlyLogins service.
func (c *Composer) Signup(to string) libemail.Message {
	return &libemail.HTMLEmail{
		To:       []string{to},
		From:     c.From,
		ReplyTo:  c.ReplyTo,
		Subject:  signupSubject,
		HtmlBody: render(signupHTMLTemplate, c),
		TextBody: render(signupTextTemplate, c),
	}
}
