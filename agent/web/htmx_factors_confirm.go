// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/tokens"
	"cattlecloud.net/onlylogins/pkg/totp"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// factorsConfirmHTMX verifies the confirmation code and persists the factor
type factorsConfirmHTMX struct {
	log         *ulog.Log
	store       database.Store
	environment runtime.Environment
	enrollments *tokens.Store[users.PendingEnrollment]
}

func (h *factorsConfirmHTMX) Path() string {
	return "/internal/factors/confirm"
}

func (h *factorsConfirmHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *factorsConfirmHTMX) Consumer() consumer {
	return component
}

func (h *factorsConfirmHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *factorsConfirmHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	code := h.codeFrom(r)

	token, ok := enrollToken(r)
	if !ok {
		return xproblem(w, errors.New("enrollment expired; please try again"), "security-error")
	}

	// peek so a mistyped code can be retried
	enrollment, ok := h.enrollments.Peek(token)
	if !ok {
		return xproblem(w, errors.New("enrollment expired; please try again"), "security-error")
	}

	if enrollment.UserID != session.Identity() {
		return deny(h.log, w, errors.New("enrollment does not belong to this session"))
	}

	if !totp.Verify(enrollment.Secret, code, time.Now()) {
		return xproblem(w, errors.New("incorrect code"), "security-error")
	}

	cypher, cerr := getCypher(r)
	if cerr != nil {
		return abort(h.log, w, cerr)
	}

	if err := h.store.Factors(cypher).Add(ctx, session.Identity(), enrollment.Label, enrollment.Secret); err != nil {
		return abort(h.log, w, err)
	}

	h.enrollments.Delete(token)
	http.SetCookie(w, clearEnrollCookie(h.environment.NonLocal()))

	label := url.QueryEscape(enrollment.Label)
	return htmx.SetRedirect(w, "/profile/security?added="+label)
}

// codeFrom extracts the six-digit confirmation code from the request
func (*factorsConfirmHTMX) codeFrom(r *http.Request) *conceal.Text {
	var code *conceal.Text
	forms.MustParse(r, forms.Schema{
		"code": forms.Secret(&code),
	})
	return code
}
