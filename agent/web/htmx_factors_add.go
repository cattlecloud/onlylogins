// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/qr"
	"cattlecloud.net/onlylogins/pkg/tokens"
	"cattlecloud.net/onlylogins/pkg/totp"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/shoenig/go-conceal"
)

// factorsAddHTMX starts a second-factor enrollment
type factorsAddHTMX struct {
	log         *ulog.Log
	store       database.Store
	environment runtime.Environment
	enrollments *tokens.Store[users.PendingEnrollment]
}

func (h *factorsAddHTMX) Path() string {
	return "/internal/factors/add"
}

func (h *factorsAddHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *factorsAddHTMX) Consumer() consumer {
	return component
}

func (h *factorsAddHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *factorsAddHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	label, passphrase := h.fields(r)

	if label == "" || len(label) >= 32 {
		return xproblem(w, errors.New("label must be 1-31 characters"), "security-error")
	}

	// require correct user passphrase to continue enrollment
	if err := verifyPassphrase(ctx, h.store, session.Identity(), passphrase); err != nil {
		if errors.Is(err, database.ErrIncorrectCredentials) {
			return xproblem(w, database.ErrIncorrectCredentials, "security-error")
		}
		return abort(h.log, w, err)
	}

	// create the totp secret
	secret := totp.Secret()

	// stash the enrollment until the user confirms they can produce codes
	token := h.enrollments.Put(users.PendingEnrollment{UserID: session.Identity(), Label: label, Secret: secret})
	http.SetCookie(w, enrollCookie(token, h.environment.NonLocal()))

	profile, perr := h.store.Users().Lookup(ctx, session.Identity())
	if perr != nil {
		return abort(h.log, w, perr)
	}

	name := fmt.Sprintf("%s (%s)", profile.Username, label)
	uri := totp.URI(name, secret)
	svg := qr.New(uri)

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "security_confirm.html",
		Fields: struct {
			QR     template.HTML
			Secret *conceal.Text
		}{
			QR:     template.HTML(svg),
			Secret: secret,
		},
	})
}

// fields extracts the label and passphrase from the add-authenticator form.
func (*factorsAddHTMX) fields(r *http.Request) (string, *conceal.Text) {
	var label string
	var passphrase *conceal.Text
	forms.MustParse(r, forms.Schema{
		"label":      forms.String(&label),
		"passphrase": forms.Secret(&passphrase),
	})
	return strings.TrimSpace(label), passphrase
}
