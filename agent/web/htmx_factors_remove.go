// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"fmt"
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// factorsRemoveHTMX removes an enrolled second factor
//
// first enforces a re-verification of the passphrase
type factorsRemoveHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *factorsRemoveHTMX) Path() string {
	return "/internal/factors/remove"
}

func (h *factorsRemoveHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *factorsRemoveHTMX) Consumer() consumer {
	return component
}

func (h *factorsRemoveHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *factorsRemoveHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	id, passphrase := h.fields(r)

	if err := verifyPassphrase(ctx, h.store, session.Identity(), passphrase); err != nil {
		if errors.Is(err, database.ErrIncorrectCredentials) {
			return xproblem(w, database.ErrIncorrectCredentials, fmt.Sprintf("security-error-%d", id))
		}
		return abort(h.log, w, err)
	}

	cypher, cerr := getCypher(r)
	if cerr != nil {
		return abort(h.log, w, cerr)
	}

	if err := h.store.Factors(cypher).Remove(ctx, session.Identity(), id); err != nil {
		return abort(h.log, w, err)
	}

	return htmx.SetRedirect(w, "/profile/security")
}

// fields extracts the factor id and passphrase from the remove form
func (*factorsRemoveHTMX) fields(r *http.Request) (records.FactorsAuto, *conceal.Text) {
	var id records.FactorsAuto
	var passphrase *conceal.Text
	forms.MustParse(r, forms.Schema{
		"id":         forms.Int(&id),
		"passphrase": forms.Secret(&passphrase),
	})
	return id, passphrase
}
