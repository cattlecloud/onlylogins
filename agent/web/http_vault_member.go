// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"net/http"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type vaultMemberHTTP struct {
	log      *ulog.Log
	store    database.Store
	emails   *emails.Queue
	composer *messages.Composer
}

func (h *vaultMemberHTTP) Path() string {
	return "/vaults/{vault}/members/{username}"
}

func (h *vaultMemberHTTP) Methods() []string {
	return []string{http.MethodDelete}
}

func (h *vaultMemberHTTP) Metric() string {
	return "vault_member"
}

func (h *vaultMemberHTTP) Consumer() consumer {
	return normal
}

func (h *vaultMemberHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodDelete: h.delete,
		},
	)
}

// delete removes a member from a vault; only an owner may remove members.
func (h *vaultMemberHTTP) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, username := h.fields(r)

	member, rerr := h.store.Users().Resolve(ctx, username)
	if rerr != nil {
		if errors.Is(rerr, database.ErrUserNotFound) {
			return problem(w, errors.New("no user with that username"))
		}
		return abort(h.log, w, rerr)
	}

	request := &sitecontent.RemoveMemberRequest{
		Vault:  vault,
		Owner:  session.Identity(),
		Member: member,
	}

	if verr := request.Validate(); verr != nil {
		return problem(w, verr)
	}

	if derr := h.store.Vaults().RemoveMember(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	// notify the removed member by email; failures must not affect removal
	h.emailRemoval(ctx, session.Identity(), member, vault)

	return htmx.SetRedirect(w, "/vaults/"+string(vault))
}

// emailRemoval emails the removed member when they have notifications enabled
func (h *vaultMemberHTTP) emailRemoval(ctx scope.C, remover, member users.Identity, uid records.VaultsUnique) {
	profile, err := h.store.Users().Lookup(ctx, member)
	if err != nil || !profile.Notifications {
		return
	}

	sender, err := h.store.Users().Lookup(ctx, remover)
	if err != nil {
		return
	}

	vault, err := h.store.Vaults().Get(ctx, remover, uid)
	if err != nil {
		return
	}

	h.emails.Submit(h.composer.VaultRemoval(profile.Email, sender.Username, vault.Label))
}

func (h *vaultMemberHTTP) fields(r *http.Request) (records.VaultsUnique, string) {
	var vault string
	var username string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&vault),
		"username": urlpath.String(&username),
	})
	return records.VaultsUnique(vault), username
}
