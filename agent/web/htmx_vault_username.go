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
	"cattlecloud.net/onlylogins/ui"
	"github.com/shoenig/go-conceal"
)

type vaultUsernameHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultUsernameHTMX) Path() string {
	return "/internal/vault/username/{action}/{vault}/{document}"
}

func (h *vaultUsernameHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *vaultUsernameHTMX) Consumer() consumer {
	return component
}

func (h *vaultUsernameHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultUsernameHTMX) get(_ scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.vaultDocumentFrom(r)

	fields := struct {
		Vault    string
		Document string
	}{
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_username_form.html",
		Fields:   fields,
	})
}

func (h *vaultUsernameHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.vaultDocumentFrom(r)

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	rawUsername := h.usernameFrom(r)

	request := &sitecontent.CreateVaultUsernameRequest{
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
		Username: rawUsername,
	}

	// validate will trim whitespace and apply the length cap
	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(request.Username))
	if err != nil {
		return abort(h.log, w, err)
	}
	request.Encrypted = ciphertext

	if _, ierr := h.store.Vaults().CreateUsername(ctx, request); ierr != nil {
		return quota(h.log, w, ierr, "usernames")
	}

	return htmx.SetRedirect(w, vaultDocumentPath(vault, document))
}

func (h *vaultUsernameHTMX) vaultDocumentFrom(r *http.Request) (records.VaultsUnique, string) {
	var v, d string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d
}

func (h *vaultUsernameHTMX) usernameFrom(r *http.Request) string {
	var raw string
	forms.MustParse(r, forms.Schema{
		"username": forms.String(&raw),
	})
	return strings.TrimSpace(raw)
}
