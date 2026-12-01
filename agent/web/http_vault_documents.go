// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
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
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

// vaultDocumentsHTTP creates a new document within a vault.
type vaultDocumentsHTTP struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultDocumentsHTTP) Path() string {
	return "/vaults/{vault}/documents"
}

func (h *vaultDocumentsHTTP) Methods() []string {
	return []string{http.MethodPost}
}

func (h *vaultDocumentsHTTP) Metric() string {
	return "vault_documents"
}

func (h *vaultDocumentsHTTP) Consumer() consumer {
	return normal
}

func (h *vaultDocumentsHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultDocumentsHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault := h.vault(r)
	label := h.label(r)

	request := &sitecontent.CreateVaultDocumentRequest{
		User:  session.Identity(),
		Vault: vault,
		Label: label,
		Slug:  sitecontent.Slugify(label),
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if _, derr := h.store.Vaults().CreateDocument(ctx, request); derr != nil {
		return quota(h.log, w, derr, "")
	}

	return htmx.SetRedirect(w, vaultDocumentPath(vault, request.Slug))
}

func (h *vaultDocumentsHTTP) vault(r *http.Request) records.VaultsUnique {
	var vault string
	urlpath.MustParse(r, urlpath.Schema{
		"vault": urlpath.String(&vault),
	})
	return records.VaultsUnique(vault)
}

func (h *vaultDocumentsHTTP) label(r *http.Request) string {
	var label string
	forms.MustParse(r, forms.Schema{
		"label": forms.String(&label),
	})
	return strings.TrimSpace(label)
}

// vaultDocumentContent holds the data for the vault document detail page.
type vaultDocumentContent struct {
	Vault    *sitecontent.Vault
	Document *sitecontent.VaultDocument
	Cypher   encrypt.Cypher
}

// vaultDocumentHTTP shows and deletes a single document within a vault.
type vaultDocumentHTTP struct {
	log         *ulog.Log
	store       database.Store
	environment runtime.Environment
	html        *template.Template
}

func (h *vaultDocumentHTTP) Path() string {
	return "/vaults/{vault}/documents/{document}"
}

func (h *vaultDocumentHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodDelete}
}

func (h *vaultDocumentHTTP) Metric() string {
	return "vault_document"
}

func (h *vaultDocumentHTTP) Consumer() consumer {
	return normal
}

func (h *vaultDocumentHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:    h.get,
			http.MethodDelete: h.delete,
		},
	)
}

func (h *vaultDocumentHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return login(h.log, w, r)
	}

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return abort(h.log, w, perr)
	}

	vault, document := h.fromPath(r)

	v, verr := h.store.Vaults().Get(ctx, session.Identity(), vault)
	if verr != nil {
		return abort(h.log, w, verr)
	}

	// unwrap the vault key with the member's personal key so the template can
	// decrypt passwords on demand
	personal, cerr := getCypher(r)
	if cerr != nil {
		return login(h.log, w, r)
	}
	vk, uerr := encrypt.Unwrap(v.WrappedKey, personal)
	if uerr != nil {
		return abort(h.log, w, uerr)
	}
	cypher := encrypt.New(vk)

	doc, derr := h.store.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	})
	if derr != nil {
		return abort(h.log, w, derr)
	}

	head := &pages.Head{
		Title:       format.PageTitle(doc.Label),
		Styles:      []string{"document.css"},
		Description: h.description(),
		Profile:     profile,
	}

	middle := &vaultDocumentContent{
		Vault:    v,
		Document: doc,
		Cypher:   cypher,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *vaultDocumentHTTP) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.fromPath(r)

	request := &sitecontent.DeleteVaultDocumentRequest{
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	}

	if verr := request.Validate(); verr != nil {
		return problem(w, verr)
	}

	if derr := h.store.Vaults().DeleteDocument(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	return htmx.SetRedirect(w, "/vaults/"+string(vault))
}

func (h *vaultDocumentHTTP) fromPath(r *http.Request) (records.VaultsUnique, string) {
	var vault, document string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&vault),
		"document": urlpath.String(&document),
	})
	return records.VaultsUnique(vault), document
}

func (h *vaultDocumentHTTP) description() string {
	const text = `
	Manage contents of a vault document.`
	return format.PageDescription(text)
}
