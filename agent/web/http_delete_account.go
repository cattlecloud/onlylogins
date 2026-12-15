// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// deleteAccountContent is the data rendered by the account deletion page.
type deleteAccountContent struct {
	CanDelete bool
}

// deleteAccountHTTP renders the account deletion confirmation page and
// permanently deletes the signed-in user's account after verifying their
// passphrase.
type deleteAccountHTTP struct {
	log     *ulog.Log
	store   database.Store
	session middles.Sessions[users.Identity]
	html    *template.Template
}

func (h *deleteAccountHTTP) Path() string {
	return "/profile/delete"
}

func (h *deleteAccountHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *deleteAccountHTTP) Metric() string {
	return "delete_account"
}

func (h *deleteAccountHTTP) Consumer() consumer {
	return normal
}

func (h *deleteAccountHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *deleteAccountHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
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

	allowed, aerr := canDeleteAccount(ctx, h.store, session.Identity())
	if aerr != nil {
		return abort(h.log, w, aerr)
	}

	head := &pages.Head{
		Title:       format.PageTitle("Delete Account"),
		Styles:      []string{"delete_account.css"},
		Description: h.description(),
		Profile:     profile,
	}

	middle := &deleteAccountContent{
		CanDelete: allowed,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *deleteAccountHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	// if user is not logged in, send them to login
	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	var passphrase *conceal.Text
	if err := forms.Parse(r, forms.Schema{
		"passphrase": forms.Secret(&passphrase),
	}); err != nil {
		return problem(w, errors.New("enter your passphrase"))
	}

	// the confirmation popup is only a convenience; verifying the passphrase
	// here is what authorizes the deletion
	if err := verifyPassphrase(ctx, h.store, session.Identity(), passphrase); err != nil {
		if errors.Is(err, database.ErrIncorrectCredentials) {
			return problem(w, errors.New("incorrect passphrase"))
		}
		return abort(h.log, w, err)
	}

	// recheck immediately before deleting; a subscription may have started or
	// been reinstated since the page was loaded
	allowed, aerr := canDeleteAccount(ctx, h.store, session.Identity())
	if aerr != nil {
		return abort(h.log, w, aerr)
	}
	if !allowed {
		h.log.W.Fmt("user %d cannot delete account while subscribed", session.Identity())
		return h.renderSubscriptionNotice(w)
	}

	h.log.I.Fmt("delete user %d", session.Identity())
	if err := h.store.Users().Delete(ctx, session.Identity()); err != nil {
		h.log.E.Fmt("unable to delete user account: %v", err)
		return abort(h.log, w, err)
	}

	// only end the session after the account has actually been deleted
	expireSession(w, h.log, h.session, session)
	return htmx.SetRedirect(w, "/")
}

// renderSubscriptionNotice replaces the deletion form with an explanation that
// the subscription must end first.
func (h *deleteAccountHTTP) renderSubscriptionNotice(w http.ResponseWriter) error {
	webtools.SetContentType(w, webtools.ContentTypeHTML)
	if err := h.html.ExecuteTemplate(w, "delete-account-subscription", nil); err != nil {
		return fmt.Errorf("unable to render subscription notice: %w", err)
	}
	return nil
}

func (h *deleteAccountHTTP) description() string {
	const text = `
	Permanently delete your OnlyLogins account and the data stored in it.`
	return format.PageDescription(text)
}
