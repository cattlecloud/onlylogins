// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"strings"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type renameVaultHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *renameVaultHTMX) Path() string {
	return "/internal/vault/rename/{vault}"
}

func (h *renameVaultHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *renameVaultHTMX) Consumer() consumer {
	return component
}

func (h *renameVaultHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *renameVaultHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	request := h.fields(r, session.Identity())

	if err := request.Validate(); err != nil {
		return xproblem(w, err, "rename-vault-error")
	}

	if rerr := h.store.Vaults().Rename(ctx, request); rerr != nil {
		return abort(h.log, w, rerr)
	}

	// the uid is unchanged; reload the vault page to show the new label
	return htmx.SetRedirect(w, "/vaults/"+string(request.Vault))
}

func (h *renameVaultHTMX) fields(r *http.Request, user users.Identity) *sitecontent.RenameVaultRequest {
	var label string
	forms.MustParse(r, forms.Schema{
		"label": forms.String(&label),
	})
	return &sitecontent.RenameVaultRequest{
		Vault: h.vault(r),
		Owner: user,
		Label: strings.TrimSpace(label),
	}
}

func (h *renameVaultHTMX) vault(r *http.Request) records.VaultsUnique {
	var vault string
	urlpath.MustParse(r, urlpath.Schema{
		"vault": urlpath.String(&vault),
	})
	return records.VaultsUnique(vault)
}
