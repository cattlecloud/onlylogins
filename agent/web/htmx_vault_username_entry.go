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

type vaultUsernameEntryHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultUsernameEntryHTMX) Path() string {
	return "/internal/vault/username/{action}/{vault}/{document}/{username}"
}

func (h *vaultUsernameEntryHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPut, http.MethodDelete}
}

func (h *vaultUsernameEntryHTMX) Consumer() consumer {
	return component
}

func (h *vaultUsernameEntryHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

func (h *vaultUsernameEntryHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, usernameID, action := h.from(r)

	if action != "edit" {
		h.log.W.Fmt("rejecting unknown vault username action %q", action)
		return abort(h.log, w, errors.New("no such username action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	dbUsername, gerr := h.store.Vaults().GetUsername(ctx, &sitecontent.GetVaultUsernameRequest{
		ID:       usernameID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	})
	if gerr != nil {
		return abort(h.log, w, gerr)
	}
	if dbUsername == nil || dbUsername.ID != usernameID {
		return abort(h.log, w, errors.New("record not found"))
	}

	fields := struct {
		ID       records.VaultUsernamesAuto
		Username string
		Vault    string
		Document string
	}{
		ID:       usernameID,
		Username: dbUsername.Unlock(cypher),
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_username_edit_form.html",
		Fields:   fields,
	})
}

func (h *vaultUsernameEntryHTMX) put(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, usernameID, action := h.from(r)

	if action != "update" {
		h.log.W.Fmt("rejecting unknown vault username action %q", action)
		return abort(h.log, w, errors.New("no such username action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	request := &sitecontent.UpdateVaultUsernameRequest{
		ID:       usernameID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
		Username: h.usernameFrom(r),
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(request.Username))
	if err != nil {
		return abort(h.log, w, err)
	}
	request.Encrypted = ciphertext

	if uerr := h.store.Vaults().UpdateUsername(ctx, request); uerr != nil {
		return abort(h.log, w, uerr)
	}

	fields := struct {
		ID       records.VaultUsernamesAuto
		Username string
		Vault    string
		Document string
	}{
		ID:       usernameID,
		Username: request.Username,
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_username_row.html",
		Fields:   fields,
	})
}

func (h *vaultUsernameEntryHTMX) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, usernameID, action := h.from(r)

	if action != "delete" {
		h.log.W.Fmt("rejecting unknown vault username action %q", action)
		return abort(h.log, w, errors.New("no such username action"))
	}

	request := &sitecontent.DeleteVaultUsernameRequest{
		ID:       usernameID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	}

	if err := request.Validate(); err != nil {
		return abort(h.log, w, err)
	}

	if derr := h.store.Vaults().DeleteUsername(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	return nil
}

func (h *vaultUsernameEntryHTMX) from(r *http.Request) (vault records.VaultsUnique, document string, username records.VaultUsernamesAuto, action string) {
	var v, d, a string
	var u records.VaultUsernamesAuto
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
		"username": urlpath.Int(&u),
	})
	return records.VaultsUnique(v), d, u, a
}

func (h *vaultUsernameEntryHTMX) usernameFrom(r *http.Request) string {
	var raw string
	forms.MustParse(r, forms.Schema{
		"username": forms.String(&raw),
	})
	return raw
}
