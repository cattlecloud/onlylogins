// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package messages

import (
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"

	"oss.indeed.com/go/libemail"
)

//go:embed vault_removal.html vault_removal.txt
var vaultRemovalFS embed.FS

const vaultRemovalSubject = "You've been removed from a vault on OnlyLogins"

var (
	vaultRemovalHTMLTemplate = htmltemplate.Must(htmltemplate.ParseFS(vaultRemovalFS, "vault_removal.html"))
	vaultRemovalTextTemplate = texttemplate.Must(texttemplate.ParseFS(vaultRemovalFS, "vault_removal.txt"))
)

// vaultRemovalInfo carries the fields rendered into the vault removal
// notification.
type vaultRemovalInfo struct {
	BaseURL string
	Remover string
	Vault   string
}

// VaultRemoval creates an HTML+Text fallback email notifying a user that they
// have been removed from a vault.
func (c *Composer) VaultRemoval(to, remover, vault string) libemail.Message {
	info := vaultRemovalInfo{
		BaseURL: c.BaseURL,
		Remover: remover,
		Vault:   vault,
	}
	return &libemail.HTMLEmail{
		To:       []string{to},
		From:     c.From,
		ReplyTo:  c.ReplyTo,
		Subject:  vaultRemovalSubject,
		HtmlBody: render(vaultRemovalHTMLTemplate, info),
		TextBody: render(vaultRemovalTextTemplate, info),
	}
}
