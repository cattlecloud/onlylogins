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
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type renameVaultDocumentHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *renameVaultDocumentHTMX) Path() string {
	return "/internal/vault/document/rename/{vault}/{document}"
}

func (h *renameVaultDocumentHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *renameVaultDocumentHTMX) Consumer() consumer {
	return component
}

func (h *renameVaultDocumentHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *renameVaultDocumentHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	request := h.fields(r, session.Identity())

	if err := request.Validate(); err != nil {
		return xproblem(w, err, "rename-document-error")
	}

	if rerr := h.store.Vaults().RenameDocument(ctx, request); rerr != nil {
		if errors.Is(rerr, database.ErrDocumentExists) {
			return xproblem(w, database.ErrDocumentExists, "rename-document-error")
		}
		return abort(h.log, w, rerr)
	}

	// the document URL changed; send the user to the new slug
	return htmx.SetRedirect(w, vaultDocumentPath(request.Vault, request.NewSlug))
}

func (h *renameVaultDocumentHTMX) fields(r *http.Request, user users.Identity) *sitecontent.RenameVaultDocumentRequest {
	var label string
	forms.MustParse(r, forms.Schema{
		"label": forms.String(&label),
	})
	vault, document := h.vaultDocumentFrom(r)
	return &sitecontent.RenameVaultDocumentRequest{
		User:     user,
		Vault:    vault,
		Document: document,
		Label:    strings.TrimSpace(label),
		NewSlug:  sitecontent.Slugify(strings.TrimSpace(label)),
	}
}

func (h *renameVaultDocumentHTMX) vaultDocumentFrom(r *http.Request) (records.VaultsUnique, string) {
	var v, d string
	urlpath.MustParse(r, urlpath.Schema{
		"vault":    urlpath.String(&v),
		"document": urlpath.String(&d),
	})
	return records.VaultsUnique(v), d
}
