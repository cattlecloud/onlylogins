// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"testing"

	"github.com/shoenig/test/must"
	"oss.indeed.com/go/libemail"
)

func TestComposer_VaultRemoval(t *testing.T) {
	t.Parallel()

	c := &Composer{
		From:    "no-reply@onlylogins.net",
		ReplyTo: "support@onlylogins.net",
		BaseURL: "https://onlylogins.net",
	}

	msg, ok := c.VaultRemoval("user@example.com", "alice", "Family").(*libemail.HTMLEmail)
	must.True(t, ok)

	must.Eq(t, vaultRemovalSubject, msg.Subject)
	must.Eq(t, c.From, msg.From)
	must.Eq(t, c.ReplyTo, msg.ReplyTo)
	must.Eq(t, []string{"user@example.com"}, msg.To)

	// the removal names the remover and vault and links only to login
	must.StrContains(t, msg.HtmlBody, "alice")
	must.StrContains(t, msg.HtmlBody, "Family")
	must.StrContains(t, msg.TextBody, "alice")
	must.StrContains(t, msg.TextBody, "Family")
	must.StrContains(t, msg.HtmlBody, "No action is necessary.")
	must.StrContains(t, msg.TextBody, "No action is necessary.")
	must.StrContains(t, msg.HtmlBody, "https://onlylogins.net/login")
	must.StrContains(t, msg.TextBody, "https://onlylogins.net/login")
	must.StrNotContains(t, msg.HtmlBody, "https://onlylogins.net/vaults")
	must.StrNotContains(t, msg.TextBody, "https://onlylogins.net/vaults")
	must.StrNotContains(t, msg.HtmlBody, "{{")
	must.StrNotContains(t, msg.TextBody, "{{")
}
