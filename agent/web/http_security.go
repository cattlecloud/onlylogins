// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"html/template"
	"net/http"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/users"
)

// securityContent is the data rendered by the second-factor management page.
type securityContent struct {
	Factors []*users.Factor
	Added   string
}

// securityHTTP renders the second-factor management page.
type securityHTTP struct {
	log   *ulog.Log
	store database.Store
	html  *template.Template
}

func (h *securityHTTP) Path() string {
	return "/profile/security"
}

func (h *securityHTTP) Methods() []string {
	return []string{http.MethodGet}
}

func (h *securityHTTP) Metric() string {
	return "profile_security"
}

func (h *securityHTTP) Consumer() consumer {
	return normal
}

func (h *securityHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet: h.get,
		},
	)
}

func (h *securityHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	// if user is not logged in, redirect to login page
	if !session.Active() {
		http.Redirect(w, r, "/login", http.StatusTemporaryRedirect)
		return nil
	}

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return perr
	}

	cypher, cerr := getCypher(r)
	if cerr != nil {
		return abort(h.log, w, cerr)
	}

	factors, ferr := h.store.Factors(cypher).List(ctx, session.Identity())
	if ferr != nil {
		return abort(h.log, w, ferr)
	}

	head := &pages.Head{
		Title:       format.PageTitle("Security"),
		Styles:      []string{"security.css"},
		Description: h.description(),
		Profile:     profile,
	}

	middle := &securityContent{
		Factors: factors,
		Added:   r.URL.Query().Get("added"),
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *securityHTTP) description() string {
	const text = `
	Manage the authenticators you use as a second factor when logging in.`
	return format.PageDescription(text)
}
