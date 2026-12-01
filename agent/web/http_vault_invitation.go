// Copyright (c) 2026 Cattle Cloud LLC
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
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type vaultInvitationHTTP struct {
	log    *ulog.Log
	store  database.Store
	cypher encrypt.Cypher
}

func (h *vaultInvitationHTTP) Path() string {
	return "/vaults/invitations/{invitation}"
}

func (h *vaultInvitationHTTP) Methods() []string {
	return []string{http.MethodPost}
}

func (h *vaultInvitationHTTP) Metric() string {
	return "vault_invitation"
}

func (h *vaultInvitationHTTP) Consumer() consumer {
	return normal
}

func (h *vaultInvitationHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

// post accepts a pending invitation; the vault key is unwrapped from the
// server cypher and re-wrapped under the invitee's personal key.
func (h *vaultInvitationHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	// the invitee's personal key, used to re-wrap the vault key
	inviteeCypher, cerr := getCypher(r)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	invitationID := h.invitation(r)

	// find the pending invitation scoped to this user
	invitations, ierr := h.store.Vaults().Invitations(ctx, session.Identity())
	if ierr != nil {
		return abort(h.log, w, ierr)
	}

	var invitation *sitecontent.VaultInvitation
	for _, inv := range invitations {
		if inv.ID == invitationID {
			invitation = inv
			break
		}
	}
	if invitation == nil {
		return problem(w, errors.New("invitation not found"))
	}

	// unwrap the vault key from the server cypher, re-wrap with the invitee's key
	vk, uerr := encrypt.Unwrap(invitation.WrappedKey, h.cypher)
	if uerr != nil {
		return abort(h.log, w, uerr)
	}
	wrapped, werr := encrypt.Wrap(vk, inviteeCypher)
	if werr != nil {
		return abort(h.log, w, werr)
	}

	request := &sitecontent.AcceptInvitationRequest{
		Invitation: invitationID,
		Invitee:    session.Identity(),
		WrappedKey: wrapped,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if aerr := h.store.Vaults().Accept(ctx, request); aerr != nil {
		return abort(h.log, w, aerr)
	}

	return htmx.SetRedirect(w, "/vaults")
}

func (h *vaultInvitationHTTP) invitation(r *http.Request) records.VaultInvitationsAuto {
	var invitation records.VaultInvitationsAuto
	urlpath.MustParse(r, urlpath.Schema{
		"invitation": urlpath.Int(&invitation),
	})
	return invitation
}
