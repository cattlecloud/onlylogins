// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"html/template"
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/shoenig/go-conceal"
)

type vaultPasswordEntryHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultPasswordEntryHTMX) Path() string {
	return "/internal/vault/password/{action}/{vault}/{document}/{password}"
}

func (h *vaultPasswordEntryHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPut, http.MethodDelete}
}

func (h *vaultPasswordEntryHTMX) Consumer() consumer {
	return component
}

func (h *vaultPasswordEntryHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

func (h *vaultPasswordEntryHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, passwordID, action := h.from(r)

	if action != "edit" {
		h.log.W.Fmt("rejecting unknown vault password action %q", action)
		return abort(h.log, w, errors.New("no such password action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	dbPassword, gerr := h.store.Vaults().GetPassword(ctx, &sitecontent.GetVaultPasswordRequest{
		ID:       passwordID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	})
	if gerr != nil {
		return abort(h.log, w, gerr)
	}
	if dbPassword == nil || dbPassword.ID != passwordID {
		return abort(h.log, w, errors.New("record not found"))
	}

	fields := struct {
		ID       records.VaultPasswordsAuto
		Password string
		Vault    string
		Document string
	}{
		ID:       passwordID,
		Password: dbPassword.Unlock(cypher),
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_password_edit_form.html",
		Fields:   fields,
	})
}

func (h *vaultPasswordEntryHTMX) put(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, passwordID, action := h.from(r)

	if action != "update" {
		h.log.W.Fmt("rejecting unknown vault password action %q", action)
		return abort(h.log, w, errors.New("no such password action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	password := h.passwordFromForm(r)

	if err := sitecontent.ValidatePassword(password); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(password))
	if err != nil {
		return abort(h.log, w, err)
	}

	request := &sitecontent.UpdateVaultPasswordRequest{
		ID:        passwordID,
		User:      session.Identity(),
		Vault:     vault,
		Document:  document,
		Encrypted: ciphertext,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if uerr := h.store.Vaults().UpdatePassword(ctx, request); uerr != nil {
		return abort(h.log, w, uerr)
	}

	fields := struct {
		ID       records.VaultPasswordsAuto
		Password string
		Vault    string
		Document string
	}{
		ID:       passwordID,
		Password: password,
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_password_row.html",
		Fields:   fields,
		Funcs:    template.FuncMap{"Mask": format.Mask},
	})
}

func (h *vaultPasswordEntryHTMX) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, passwordID, action := h.from(r)

	if action != "delete" {
		h.log.W.Fmt("rejecting unknown vault password action %q", action)
		return abort(h.log, w, errors.New("no such password action"))
	}

	request := &sitecontent.DeleteVaultPasswordRequest{
		ID:       passwordID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	}

	if err := request.Validate(); err != nil {
		return abort(h.log, w, err)
	}

	if derr := h.store.Vaults().DeletePassword(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	return nil
}

func (h *vaultPasswordEntryHTMX) from(r *http.Request) (vault records.VaultsUnique, document string, password records.VaultPasswordsAuto, action string) {
	var v, d, a string
	var p records.VaultPasswordsAuto
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
		"password": urlpath.Int(&p),
	})
	return records.VaultsUnique(v), d, p, a
}

func (h *vaultPasswordEntryHTMX) passwordFromForm(r *http.Request) string {
	var raw string
	forms.MustParse(r, forms.Schema{
		"password": forms.String(&raw),
	})
	return raw
}
