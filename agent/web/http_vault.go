// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"html/template"
	"net/http"
	"strings"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type vaultContent struct {
	Vault     *sitecontent.Vault
	Members   []*sitecontent.VaultMember
	Documents []*sitecontent.VaultDocumentListing
	IsOwner   bool
	Self      string
}

type vaultHTTP struct {
	log         *ulog.Log
	store       database.Store
	cypher      encrypt.Cypher
	emails      *emails.Queue
	composer    *messages.Composer
	environment runtime.Environment
	html        *template.Template
}

func (h *vaultHTTP) Path() string {
	return "/vaults/{vault}"
}

func (h *vaultHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost, http.MethodDelete}
}

func (h *vaultHTTP) Metric() string {
	return "vault"
}

func (h *vaultHTTP) Consumer() consumer {
	return normal
}

func (h *vaultHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:    h.get,
			http.MethodPost:   h.post,
			http.MethodDelete: h.delete,
		},
	)
}

func (h *vaultHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	// if user is not logged in, redirect to login page
	if !session.Active() {
		http.Redirect(w, r, "/login", http.StatusTemporaryRedirect)
		return nil
	}

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return abort(h.log, w, perr)
	}

	uid := h.vault(r)

	vault, verr := h.store.Vaults().Get(ctx, session.Identity(), uid)
	if verr != nil {
		return abort(h.log, w, verr)
	}

	members, merr := h.store.Vaults().Members(ctx, session.Identity(), uid)
	if merr != nil {
		return abort(h.log, w, merr)
	}

	documents, derr := h.store.Vaults().ListDocuments(ctx, &sitecontent.ListVaultDocumentsRequest{
		User:  session.Identity(),
		Vault: uid,
	})
	if derr != nil {
		return abort(h.log, w, derr)
	}

	head := &pages.Head{
		Title:       format.PageTitle(vault.Label),
		Styles:      []string{"vault.css"},
		Description: h.description(),
		Profile:     profile,
	}

	middle := &vaultContent{
		Vault:     vault,
		Members:   members,
		Documents: documents,
		IsOwner:   vault.Role == records.VaultRoleOwner,
		Self:      profile.Username,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *vaultHTTP) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	request := &sitecontent.DeleteVaultRequest{
		UID:  h.vault(r),
		User: session.Identity(),
	}

	if verr := request.Validate(); verr != nil {
		return problem(w, verr)
	}

	if derr := h.store.Vaults().Delete(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	// the vault no longer exists; send the user back to the vault list
	return htmx.SetRedirect(w, "/vaults")
}

// post invites a user to the vault; only an owner may invite members.
func (h *vaultHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	// the owner's personal key unwraps the vault key so we can re-wrap it
	// under the server cypher for the pending invitation
	ownerCypher, oerr := getCypher(r)
	if oerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	uid := h.vault(r)
	username, role := h.inviteFields(r)

	// resolve the invitee by username
	invitee, rerr := h.store.Users().Resolve(ctx, username)
	if rerr != nil {
		if errors.Is(rerr, database.ErrUserNotFound) {
			return xproblem(w, errors.New("no user with that username"), "invite-error")
		}
		return abort(h.log, w, rerr)
	}

	// unwrap the vault key with the owner's key, re-wrap with the server cypher
	vault, verr := h.store.Vaults().Get(ctx, session.Identity(), uid)
	if verr != nil {
		return abort(h.log, w, verr)
	}
	vk, uerr := encrypt.Unwrap(vault.WrappedKey, ownerCypher)
	if uerr != nil {
		return abort(h.log, w, uerr)
	}
	wrapped, werr := encrypt.Wrap(vk, h.cypher)
	if werr != nil {
		return abort(h.log, w, werr)
	}

	request := &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    session.Identity(),
		Invitee:    invitee,
		Role:       records.VaultRolesEnum(role),
		WrappedKey: wrapped,
	}

	if err := request.Validate(); err != nil {
		return xproblem(w, err, "invite-error")
	}

	if ierr := h.store.Vaults().Invite(ctx, request); ierr != nil {
		return abort(h.log, w, ierr)
	}

	// notify the invitee by email; failures must not affect the invitation
	h.emailInvite(ctx, session.Identity(), invitee, vault.Label)

	return htmx.SetRedirect(w, "/vaults/"+string(uid))
}

func (h *vaultHTTP) emailInvite(ctx scope.C, inviter, invitee users.Identity, label string) {
	rx, err := h.store.Users().Lookup(ctx, invitee)
	if err != nil || !rx.Notifications {
		return
	}

	tx, err := h.store.Users().Lookup(ctx, inviter)
	if err != nil {
		return
	}

	h.emails.Submit(h.composer.VaultInvite(rx.Email, tx.Username, label))
}

func (h *vaultHTTP) vault(r *http.Request) records.VaultsUnique {
	var vault string
	urlpath.MustParse(r, urlpath.Schema{
		"vault": urlpath.String(&vault),
	})
	return records.VaultsUnique(vault)
}

func (h *vaultHTTP) inviteFields(r *http.Request) (string, int) {
	var username string
	var role int
	forms.MustParse(r, forms.Schema{
		"username": forms.String(&username),
		"role":     forms.Int(&role),
	})
	return strings.TrimSpace(username), role
}

func (h *vaultHTTP) description() string {
	const text = `
	Manage a vault and its members.`
	return format.PageDescription(text)
}
