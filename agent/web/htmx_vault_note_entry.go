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

type vaultNoteEntryHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultNoteEntryHTMX) Path() string {
	return "/internal/vault/note/{action}/{vault}/{document}/{note}"
}

func (h *vaultNoteEntryHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPut, http.MethodDelete}
}

func (h *vaultNoteEntryHTMX) Consumer() consumer {
	return component
}

func (h *vaultNoteEntryHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

func (h *vaultNoteEntryHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, noteID, action := h.from(r)

	if action != "edit" {
		h.log.W.Fmt("rejecting unknown vault note action %q", action)
		return abort(h.log, w, errors.New("no such note action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	dbNote, gerr := h.store.Vaults().GetNote(ctx, &sitecontent.GetVaultNoteRequest{
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	})
	if gerr != nil {
		return abort(h.log, w, gerr)
	}
	if dbNote == nil || dbNote.ID != noteID {
		return abort(h.log, w, errors.New("record not found"))
	}

	current := dbNote.Unlock(cypher)

	fields := struct {
		ID       records.VaultNotesAuto
		Note     string
		Vault    string
		Document string
	}{
		ID:       noteID,
		Note:     current,
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_note_edit_form.html",
		Fields:   fields,
	})
}

func (h *vaultNoteEntryHTMX) put(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, noteID, action := h.from(r)

	if action != "update" {
		h.log.W.Fmt("rejecting unknown vault note action %q", action)
		return abort(h.log, w, errors.New("no such note action"))
	}

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	raw := h.noteFromForm(r)

	if err := sitecontent.ValidateNote(raw); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(raw))
	if err != nil {
		return abort(h.log, w, err)
	}

	request := &sitecontent.UpdateVaultNoteRequest{
		ID:        noteID,
		User:      session.Identity(),
		Vault:     vault,
		Document:  document,
		Encrypted: ciphertext,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if uerr := h.store.Vaults().UpdateNote(ctx, request); uerr != nil {
		return abort(h.log, w, uerr)
	}

	fields := struct {
		ID       records.VaultNotesAuto
		Note     string
		Vault    string
		Document string
	}{
		ID:       noteID,
		Note:     raw,
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_note_panel.html",
		Fields:   fields,
	})
}

func (h *vaultNoteEntryHTMX) delete(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, noteID, action := h.from(r)

	if action != "delete" {
		h.log.W.Fmt("rejecting unknown vault note action %q", action)
		return abort(h.log, w, errors.New("no such note action"))
	}

	request := &sitecontent.DeleteVaultNoteRequest{
		ID:       noteID,
		User:     session.Identity(),
		Vault:    vault,
		Document: document,
	}

	if err := request.Validate(); err != nil {
		return abort(h.log, w, err)
	}

	if derr := h.store.Vaults().DeleteNote(ctx, request); derr != nil {
		return abort(h.log, w, derr)
	}

	fields := struct {
		Vault    string
		Document string
	}{
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_note_add_btn_oob.html",
		Fields:   fields,
	})
}

func (h *vaultNoteEntryHTMX) from(r *http.Request) (vault records.VaultsUnique, document string, note records.VaultNotesAuto, action string) {
	var v, d, a string
	var n records.VaultNotesAuto
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
		"note":     urlpath.Int(&n),
	})
	return records.VaultsUnique(v), d, n, a
}

func (h *vaultNoteEntryHTMX) noteFromForm(r *http.Request) string {
	var note string
	forms.MustParse(r, forms.Schema{
		"note": forms.String(&note),
	})
	return note
}
