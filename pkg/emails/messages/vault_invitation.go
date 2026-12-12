// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"

	"oss.indeed.com/go/libemail"
)

//go:embed vault_invitation.html vault_invitation.txt
var vaultInviteFS embed.FS

const vaultInviteSubject = "You've been invited to a vault on OnlyLogins"

var (
	vaultInviteHTMLTemplate = htmltemplate.Must(htmltemplate.ParseFS(vaultInviteFS, "vault_invitation.html"))
	vaultInviteTextTemplate = texttemplate.Must(texttemplate.ParseFS(vaultInviteFS, "vault_invitation.txt"))
)

// vaultInviteInfo carries the fields rendered into the vault invitation
type vaultInviteInfo struct {
	BaseURL string
	Inviter string
	Vault   string
}

// VaultInvite creates an HTML+Text fallback email notifying a user that
// they have been invited to join a vault
func (c *Composer) VaultInvite(to, inviter, vault string) libemail.Message {
	info := vaultInviteInfo{
		BaseURL: c.BaseURL,
		Inviter: inviter,
		Vault:   vault,
	}
	return &libemail.HTMLEmail{
		To:       []string{to},
		From:     c.From,
		ReplyTo:  c.ReplyTo,
		Subject:  vaultInviteSubject,
		HtmlBody: render(vaultInviteHTMLTemplate, info),
		TextBody: render(vaultInviteTextTemplate, info),
	}
}
