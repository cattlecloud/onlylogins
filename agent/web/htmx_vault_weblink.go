// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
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
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/shoenig/go-conceal"
)

type vaultWeblinkHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultWeblinkHTMX) Path() string {
	return "/internal/vault/weblink/{action}/{vault}/{document}"
}

func (h *vaultWeblinkHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *vaultWeblinkHTMX) Consumer() consumer {
	return component
}

func (h *vaultWeblinkHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultWeblinkHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, action := h.from(r)

	switch action {
	case "add":
		return h.add(w, vault, document)
	case "list":
		return h.list(ctx, w, r, session.Identity(), vault, document)
	default:
		h.log.W.Fmt("rejecting unknown vault weblink action %q", action)
		return abort(h.log, w, errors.New("no such weblink action"))
	}
}

// add renders the inline form used to create a new weblink.
func (h *vaultWeblinkHTMX) add(w http.ResponseWriter, vault records.VaultsUnique, document string) error {
	fields := struct {
		Vault    string
		Document string
	}{
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_weblink_form.html",
		Fields:   fields,
	})
}

// list renders the decrypted weblinks for a document as a read-only list.
func (h *vaultWeblinkHTMX) list(ctx scope.C, w http.ResponseWriter, r *http.Request, user users.Identity, vault records.VaultsUnique, document string) error {
	cypher, cerr := vaultCypher(ctx, h.store, r, user, vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	request := &sitecontent.ListVaultWeblinksRequest{
		User:     user,
		Vault:    vault,
		Document: document,
	}
	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	weblinks, werr := h.store.Vaults().ListWeblinks(ctx, request)
	if werr != nil {
		return abort(h.log, w, werr)
	}

	fields := struct {
		Weblinks []*sitecontent.VaultWeblink
		Cypher   encrypt.Cypher
	}{
		Weblinks: weblinks,
		Cypher:   cypher,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "weblink_list.html",
		Fields:   fields,
	})
}

func (h *vaultWeblinkHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.vaultDocumentFrom(r)

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	rawURL := h.urlFrom(r)

	request := &sitecontent.CreateVaultWeblinkRequest{
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
		URL:      rawURL,
	}

	// validate will normalize the URL if needed
	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(request.URL))
	if err != nil {
		return abort(h.log, w, err)
	}
	request.Encrypted = ciphertext

	if _, ierr := h.store.Vaults().CreateWeblink(ctx, request); ierr != nil {
		return quota(h.log, w, ierr, "web links")
	}

	return htmx.SetRedirect(w, vaultDocumentPath(vault, document))
}

func (h *vaultWeblinkHTMX) vaultDocumentFrom(r *http.Request) (records.VaultsUnique, string) {
	var v, d string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d
}

func (h *vaultWeblinkHTMX) from(r *http.Request) (vault records.VaultsUnique, document, action string) {
	var v, d, a string
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d, a
}

func (h *vaultWeblinkHTMX) urlFrom(r *http.Request) string {
	var raw string
	forms.MustParse(r, forms.Schema{
		"url": forms.String(&raw),
	})
	return strings.TrimSpace(raw)
}
