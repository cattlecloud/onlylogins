// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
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

type vaultWeblinkEntryHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultWeblinkEntryHTMX) Path() string {
	return "/internal/vault/weblink/{action}/{vault}/{document}/{weblink}"
}

func (h *vaultWeblinkEntryHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPut, http.MethodDelete}
}

func (h *vaultWeblinkEntryHTMX) Consumer() consumer {
	return component
}

func (h *vaultWeblinkEntryHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:    h.get,
			http.MethodPut:    h.put,
			http.MethodDelete: h.delete,
		},
	)
}

// get renders the inline edit form for a single weblink.
func (h *vaultWeblinkEntryHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, weblinkID, action := h.from(r)

	if action != "edit" {
		h.log.W.Fmt("rejecting unknown vault weblink action %q", action)
		return abort(h.log, w, errors.New("no such weblink action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	dbWeblink, gerr := h.store.Vaults().GetWeblink(ctx, &sitecontent.GetVaultWeblinkRequest{
		ID:       weblinkID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	})
	if gerr != nil {
		return abort(h.log, w, gerr)
	}
	if dbWeblink == nil || dbWeblink.ID != weblinkID {
		return abort(h.log, w, errors.New("record not found"))
	}

	fields := struct {
		ID       records.VaultWeblinksAuto
		URL      string
		Vault    string
		Document string
	}{
		ID:       weblinkID,
		URL:      dbWeblink.Unlock(cypher),
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_weblink_edit_form.html",
		Fields:   fields,
	})
}

// put updates the URL of a single weblink and returns the rendered row.
func (h *vaultWeblinkEntryHTMX) put(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, weblinkID, action := h.from(r)

	if action != "update" {
		h.log.W.Fmt("rejecting unknown vault weblink action %q", action)
		return abort(h.log, w, errors.New("no such weblink action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	request := &sitecontent.UpdateVaultWeblinkRequest{
		ID:       weblinkID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
		URL:      h.urlFrom(r),
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(request.URL))
	if err != nil {
		return abort(h.log, w, err)
	}
	request.Encrypted = ciphertext

	if uerr := h.store.Vaults().UpdateWeblink(ctx, request); uerr != nil {
		return abort(h.log, w, uerr)
	}

	fields := struct {
		ID       records.VaultWeblinksAuto
		URL      string
		Vault    string
		Document string
	}{
		ID:       weblinkID,
		URL:      request.URL,
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_weblink_row.html",
		Fields:   fields,
	})
}

// delete removes a single weblink row.
func (h *vaultWeblinkEntryHTMX) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, weblinkID, action := h.from(r)

	if action != "delete" {
		h.log.W.Fmt("rejecting unknown vault weblink action %q", action)
		return abort(h.log, w, errors.New("no such weblink action"))
	}

	request := &sitecontent.DeleteVaultWeblinkRequest{
		ID:       weblinkID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	}

	if err := request.Validate(); err != nil {
		return abort(h.log, w, err)
	}

	if derr := h.store.Vaults().DeleteWeblink(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	return nil
}

func (h *vaultWeblinkEntryHTMX) from(r *http.Request) (vault records.VaultsUnique, document string, weblink records.VaultWeblinksAuto, action string) {
	var v, d, a string
	var w records.VaultWeblinksAuto
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
		"weblink":  urlpath.Int(&w),
	})
	return records.VaultsUnique(v), d, w, a
}

func (h *vaultWeblinkEntryHTMX) urlFrom(r *http.Request) string {
	var raw string
	forms.MustParse(r, forms.Schema{
		"url": forms.String(&raw),
	})
	return raw
}
