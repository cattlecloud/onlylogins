// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"html/template"
	"net/http"
	"strings"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/codes"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type vaultsContent struct {
	Vaults      []*sitecontent.VaultListing
	Invitations []*sitecontent.VaultInvitation
}

type vaultsHTTP struct {
	log         *ulog.Log
	environment runtime.Environment
	store       database.Store
	html        *template.Template
}

func (h *vaultsHTTP) Path() string {
	return "/vaults"
}

func (h *vaultsHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *vaultsHTTP) Metric() string {
	return "vaults"
}

func (h *vaultsHTTP) Consumer() consumer {
	return normal
}

func (h *vaultsHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *vaultsHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	// if user is not logged in, redirect to login page
	if !session.Active() {
		http.Redirect(w, r, "/login", http.StatusTemporaryRedirect)
		return nil
	}

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return abort(h.log, w, perr)
	}

	vaults, verr := h.store.Vaults().List(ctx, session.Identity())
	if verr != nil {
		return abort(h.log, w, verr)
	}

	invitations, ierr := h.store.Vaults().Invitations(ctx, session.Identity())
	if ierr != nil {
		return abort(h.log, w, ierr)
	}

	head := &pages.Head{
		Title:       format.PageTitle("Vaults"),
		Styles:      []string{"vaults.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	middle := &vaultsContent{
		Vaults:      vaults,
		Invitations: invitations,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *vaultsHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	// if user is not logged in, redirect to login page
	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	// recover the owner's personal key so we can wrap the fresh vault key
	cypher, cerr := getCypher(r)
	if cerr != nil {
		return htmx.SetRedirect(w, "/login")
	}

	// generate the shared vault key and wrap it with the owner's key
	vk := encrypt.Key()
	wrapped, werr := encrypt.Wrap(vk, cypher)
	if werr != nil {
		return abort(h.log, w, werr)
	}

	request := &sitecontent.CreateVaultRequest{
		UID:        records.VaultsUnique(codes.New()),
		Label:      h.label(r),
		Owner:      session.Identity(),
		WrappedKey: wrapped,
	}

	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	if cerr := h.store.Vaults().Create(ctx, request); cerr != nil {
		return abort(h.log, w, cerr)
	}

	// send the user to the newly created vault's detail page
	return htmx.SetRedirect(w, "/vaults/"+string(request.UID))
}

func (h *vaultsHTTP) label(r *http.Request) string {
	var label string
	forms.MustParse(r, forms.Schema{
		"label": forms.String(&label),
	})
	return strings.TrimSpace(label)
}

func (h *vaultsHTTP) description() string {
	const text = `
	Vaults let you securely share usernames, passwords, and other documents
	with your team, friends, or family.`
	return format.PageDescription(text)
}
