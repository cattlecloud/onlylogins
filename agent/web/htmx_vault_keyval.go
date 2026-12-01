// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"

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

type vaultKeyvalHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultKeyvalHTMX) Path() string {
	return "/internal/vault/keyval/{action}/{vault}/{document}"
}

func (h *vaultKeyvalHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *vaultKeyvalHTMX) Consumer() consumer {
	return component
}

func (h *vaultKeyvalHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultKeyvalHTMX) get(_ scope.C, w http.ResponseWriter, r *http.Request) error {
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
		Filename: "vault_keyval_form.html",
		Fields:   fields,
	})
}

func (h *vaultKeyvalHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.vaultDocumentFrom(r)

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	key, value := h.kvFromForm(r)

	// validate the plaintext value before encrypting so we never materialize
	// an invalid request struct
	if err := sitecontent.ValidateKeyvalValue(value); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(value))
	if err != nil {
		return abort(h.log, w, err)
	}

	request := &sitecontent.CreateVaultKeyvalRequest{
		User:      session.Identity(),
		Vault:     vault,
		Document:  document,
		Key:       key,
		Encrypted: ciphertext,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if _, ierr := h.store.Vaults().CreateKeyval(ctx, request); ierr != nil {
		return quota(h.log, w, ierr, "key/value pairs")
	}

	return htmx.SetRedirect(w, vaultDocumentPath(vault, document))
}

func (h *vaultKeyvalHTMX) vaultDocumentFrom(r *http.Request) (records.VaultsUnique, string) {
	var v, d string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d
}

func (h *vaultKeyvalHTMX) kvFromForm(r *http.Request) (string, string) {
	var key, value string
	forms.MustParse(r, forms.Schema{
		"key":   forms.String(&key),
		"value": forms.String(&value),
	})
	return key, value
}
