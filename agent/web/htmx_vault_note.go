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

type vaultNoteHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultNoteHTMX) Path() string {
	return "/internal/vault/note/{action}/{vault}/{document}"
}

func (h *vaultNoteHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *vaultNoteHTMX) Consumer() consumer {
	return component
}

func (h *vaultNoteHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultNoteHTMX) get(_ scope.C, w http.ResponseWriter, r *http.Request) error {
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
		Filename: "vault_note_form.html",
		Fields:   fields,
	})
}

func (h *vaultNoteHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.vaultDocumentFrom(r)

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	raw := h.noteFrom(r)

	if err := sitecontent.ValidateNote(raw); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(raw))
	if err != nil {
		return abort(h.log, w, err)
	}

	request := &sitecontent.CreateVaultNoteRequest{
		User:      session.Identity(),
		Vault:     vault,
		Document:  document,
		Encrypted: ciphertext,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if _, ierr := h.store.Vaults().CreateNote(ctx, request); ierr != nil {
		return abort(h.log, w, ierr)
	}

	return htmx.SetRedirect(w, vaultDocumentPath(vault, document))
}

func (h *vaultNoteHTMX) vaultDocumentFrom(r *http.Request) (records.VaultsUnique, string) {
	var v, d string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d
}

func (h *vaultNoteHTMX) noteFrom(r *http.Request) string {
	var raw string
	forms.MustParse(r, forms.Schema{
		"note": forms.String(&raw),
	})
	return raw
}
