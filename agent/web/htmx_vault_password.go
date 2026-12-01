// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"html/template"
	"net/http"
	"path"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/generate"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/shoenig/go-conceal"
)

// vaultCypher recovers the vault key cypher for the given member by unwrapping
// the vault key with their personal key from the session cookie.
func vaultCypher(ctx scope.C, store database.Store, r *http.Request, user users.Identity, vault records.VaultsUnique) (encrypt.Cypher, error) {
	personal, perr := getCypher(r)
	if perr != nil {
		return nil, perr
	}

	v, verr := store.Vaults().Get(ctx, user, vault)
	if verr != nil {
		return nil, verr
	}

	vk, uerr := encrypt.Unwrap(v.WrappedKey, personal)
	if uerr != nil {
		return nil, uerr
	}

	return encrypt.New(vk), nil
}

// vaultDocumentPath builds the URL of a vault document detail page.
func vaultDocumentPath(vault records.VaultsUnique, document string) string {
	return path.Join("/vaults", string(vault), "documents", document)
}

type vaultPasswordHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *vaultPasswordHTMX) Path() string {
	return "/internal/vault/password/{action}/{vault}/{document}"
}

func (h *vaultPasswordHTMX) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *vaultPasswordHTMX) Consumer() consumer {
	return component
}

func (h *vaultPasswordHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultPasswordHTMX) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document, action := h.from(r)

	switch action {
	case "add":
		return h.add(w, vault, document)
	case "generate":
		return h.generate(w)
	case "list":
		return h.list(ctx, w, r, session.Identity(), vault, document)
	default:
		h.log.W.Fmt("rejecting unknown vault password action %q", action)
		return abort(h.log, w, errors.New("no such password action"))
	}
}

// add renders the inline form used to create a new password in a vault document.
func (h *vaultPasswordHTMX) add(w http.ResponseWriter, vault records.VaultsUnique, document string) error {
	fields := struct {
		Vault    string
		Document string
	}{
		Vault:    string(vault),
		Document: document,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "vault_password_form.html",
		Fields:   fields,
	})
}

// generate produces a random password and returns the input fragment pre-filled.
func (h *vaultPasswordHTMX) generate(w http.ResponseWriter) error {
	result := generate.Generate(&generate.Options{
		Length: 20,
		Charsets: []generate.Charset{
			generate.CharsetLower,
			generate.CharsetUpper,
			generate.CharsetDigits,
			generate.CharsetSymbols,
		},
		Exclude: true,
	})

	webtools.DisableCacheControl(w)

	fields := struct {
		Password string
	}{
		Password: result.Secret.Unveil(),
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "password_generate.html",
		Fields:   fields,
	})
}

// list renders the vault document passwords as masked rows.
func (h *vaultPasswordHTMX) list(ctx scope.C, w http.ResponseWriter, r *http.Request, user users.Identity, vault records.VaultsUnique, document string) error {
	cypher, cerr := vaultCypher(ctx, h.store, r, user, vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	request := &sitecontent.ListVaultPasswordsRequest{
		User:     user,
		Vault:    vault,
		Document: document,
	}
	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	passwords, perr := h.store.Vaults().ListPasswords(ctx, request)
	if perr != nil {
		return abort(h.log, w, perr)
	}

	fields := struct {
		Passwords []*sitecontent.VaultPassword
		Cypher    encrypt.Cypher
	}{
		Passwords: passwords,
		Cypher:    cypher,
	}

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "password_list.html",
		Fields:   fields,
		Funcs:    template.FuncMap{"Mask": format.Mask},
	})
}

func (h *vaultPasswordHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	vault, document := h.vaultDocumentFrom(r)

	cypher, cerr := vaultCypher(ctx, h.store, r, session.Identity(), vault)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	password := h.passwordFrom(r)

	if err := sitecontent.ValidatePassword(password); err != nil {
		return problem(w, err)
	}

	ciphertext, err := cypher.Encrypt(conceal.New(password))
	if err != nil {
		return abort(h.log, w, err)
	}

	request := &sitecontent.CreateVaultPasswordRequest{
		User:      session.Identity(),
		Vault:     vault,
		Document:  document,
		Encrypted: ciphertext,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if _, ierr := h.store.Vaults().CreatePassword(ctx, request); ierr != nil {
		return quota(h.log, w, ierr, "passwords")
	}

	return htmx.SetRedirect(w, vaultDocumentPath(vault, document))
}

func (h *vaultPasswordHTMX) from(r *http.Request) (vault records.VaultsUnique, document, action string) {
	var v, d, a string
	urlpath.MustParse(r, urlpath.Schema{
		"action":   urlpath.String(&a),
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d, a
}

func (h *vaultPasswordHTMX) vaultDocumentFrom(r *http.Request) (records.VaultsUnique, string) {
	var v, d string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d
}

func (h *vaultPasswordHTMX) passwordFrom(r *http.Request) string {
	var password string
	forms.MustParse(r, forms.Schema{
		"password": forms.String(&password),
	})
	return password
}
