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

type vaultKeyvalEntryHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultKeyvalEntryHTMX) Path() string {
	return "/internal/vault/keyval/{action}/{vault}/{document}/{keyval}"
}

func (h *vaultKeyvalEntryHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPut, http.MethodDelete}
}

func (h *vaultKeyvalEntryHTMX) Consumer() consumer {
	return component
}

func (h *vaultKeyvalEntryHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

func (h *vaultKeyvalEntryHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, keyvalID, action := h.from(r)

	if action != "edit" {
		h.log.W.Fmt("rejecting unknown vault keyval action %q", action)
		return abort(h.log, w, errors.New("no such keyval action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	kv, kverr := h.store.Vaults().GetKeyval(ctx, &sitecontent.GetVaultKeyvalRequest{
		ID:       keyvalID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	})
	if kverr != nil {
		return abort(h.log, w, kverr)
	}
	if kv == nil || kv.ID != keyvalID {
		return abort(h.log, w, errors.New("kv not found"))
	}

	fields := struct {
		ID       records.VaultKeyvalsAuto
		Key      string
		Value    string
		Vault    string
		Document string
	}{
		ID:       keyvalID,
		Key:      kv.K.Unveil(),
		Value:    kv.Unlock(cypher),
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_keyval_edit_form.html",
		Fields:   fields,
	})
}

func (h *vaultKeyvalEntryHTMX) put(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, keyvalID, action := h.from(r)

	if action != "update" {
		h.log.W.Fmt("rejecting unknown vault keyval action %q", action)
		return abort(h.log, w, errors.New("no such keyval action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	key, value := h.kvFromForm(r)

	if err := sitecontent.ValidateKeyvalValue(value); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(value))
	if err != nil {
		return abort(h.log, w, err)
	}

	request := &sitecontent.UpdateVaultKeyvalRequest{
		ID:        keyvalID,
		User:      session.Identity(),
		Vault:     vault,
		Document:  document,
		Key:       key,
		Encrypted: ciphertext,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if uerr := h.store.Vaults().UpdateKeyval(ctx, request); uerr != nil {
		return abort(h.log, w, uerr)
	}

	fields := struct {
		ID       records.VaultKeyvalsAuto
		Key      string
		Value    string
		Vault    string
		Document string
	}{
		ID:       keyvalID,
		Key:      request.Key,
		Value:    value,
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_keyval_row.html",
		Fields:   fields,
		Funcs:    template.FuncMap{"Mask": format.Mask},
	})
}

func (h *vaultKeyvalEntryHTMX) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, keyvalID, action := h.from(r)

	if action != "delete" {
		h.log.W.Fmt("rejecting unknown vault keyval action %q", action)
		return abort(h.log, w, errors.New("no such keyval action"))
	}

	request := &sitecontent.DeleteVaultKeyvalRequest{
		ID:       keyvalID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	}

	if err := request.Validate(); err != nil {
		return abort(h.log, w, err)
	}

	if derr := h.store.Vaults().DeleteKeyval(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	return nil
}

func (h *vaultKeyvalEntryHTMX) from(r *http.Request) (vault records.VaultsUnique, document string, keyval records.VaultKeyvalsAuto, action string) {
	var v, d, a string
	var k records.VaultKeyvalsAuto
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
		"keyval":   urlpath.Int(&k),
	})
	return records.VaultsUnique(v), d, k, a
}

func (h *vaultKeyvalEntryHTMX) kvFromForm(r *http.Request) (string, string) {
	var key, value string
	forms.MustParse(r, forms.Schema{
		"key":   forms.String(&key),
		"value": forms.String(&value),
	})
	return key, value
}
