// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"testing"

	"github.com/shoenig/test/must"
	"oss.indeed.com/go/libemail"
)

func TestComposer_Signup(t *testing.T) {
	t.Parallel()

	c := &Composer{
		From:    "no-reply@onlylogins.net",
		ReplyTo: "support@onlylogins.net",
		BaseURL: "https://onlylogins.net",
	}

	msg, ok := c.Signup("user@example.com").(*libemail.HTMLEmail)
	must.True(t, ok)

	must.Eq(t, signupSubject, msg.Subject)
	must.Eq(t, c.From, msg.From)
	must.Eq(t, c.ReplyTo, msg.ReplyTo)
	must.Eq(t, []string{"user@example.com"}, msg.To)

	// links must be built from the configured base URL, and no template
	// actions may remain in the rendered output
	must.StrContains(t, msg.HtmlBody, "https://onlylogins.net/login")
	must.StrContains(t, msg.TextBody, "https://onlylogins.net/login")
	must.StrNotContains(t, msg.HtmlBody, "{{")
	must.StrNotContains(t, msg.TextBody, "{{")
}
