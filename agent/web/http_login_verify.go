// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/pkg/totp"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// loginVerifyHTTP renders and processes the second-factor step of a login
type loginVerifyHTTP struct {
	loggingIn
	html *template.Template
}

func (h *loginVerifyHTTP) Path() string {
	return "/login/verify"
}

func (h *loginVerifyHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *loginVerifyHTTP) Metric() string {
	return "login_verify"
}

func (h *loginVerifyHTTP) Consumer() consumer {
	return normal
}

func (h *loginVerifyHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

// get renders the second-factor challenge, but only when a pending login
// exists; otherwise the user is sent back to the login page.
func (h *loginVerifyHTTP) get(_ scope.C, w http.ResponseWriter, r *http.Request) error {
	token, ok := getPendingToken(r)
	if !ok {
		return redirect(w, r, "/login", http.StatusTemporaryRedirect)
	}

	if _, ok := h.logins.Peek(token); !ok {
		return redirect(w, r, "/login", http.StatusTemporaryRedirect)
	}

	type page struct {
		Canonical template.URL
	}

	content := &page{
		Canonical: h.environment.Canonical("%s", h.Path()),
	}

	if err := h.html.Execute(w, content); err != nil {
		return fmt.Errorf("unable to render verify page: %w", err)
	}

	return nil
}

// post verifies the submitted code and completes the login on success.
func (h *loginVerifyHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	ip := webtools.Origins(r).From()

	// reject abusive bursts before doing any expensive work
	if !h.limiter.Allow(ip) {
		h.count("ol_logins_limited_total")
		return problem(w, ErrManyAttempts)
	}

	// consume the pending login state (single-use)
	token, ok := getPendingToken(r)
	if !ok {
		return problem(w, errors.New("login expired; please try again"))
	}

	login, ok := h.logins.Get(token)
	if !ok {
		return problem(w, errors.New("login expired; please try again"))
	}

	// the token is gone either way; drop the cookie
	http.SetCookie(w, h.clearPendingCookie())

	request := &users.LoginRequest{
		Username:  login.Username,
		UserAgent: webtools.Origins(r).UserAgent.String,
		IP:        ip,
	}

	cypher := encrypt.New(login.Key)

	factors, ferr := h.store.Factors(cypher).Secrets(ctx, login.ID)
	if ferr != nil {
		return abort(h.log, w, ferr)
	}

	code := h.codeFrom(r)

	var matched *users.FactorSecret
	for i := range factors {
		if totp.Verify(factors[i].Secret, code, time.Now()) {
			matched = &factors[i]
			break
		}
	}

	if matched == nil {
		go func() { h.audit(request, false) }()
		return problem(w, errors.New("incorrect two-factor code"))
	}

	// record that this factor was used
	_ = h.store.Factors(cypher).Touch(ctx, login.ID, matched.ID)

	go func() { h.audit(request, true) }()

	return h.completeLogin(ctx, w, r, login.ID, login.Key, request)
}

// codeFrom extracts the TOTP code from the request
func (*loginVerifyHTTP) codeFrom(r *http.Request) *conceal.Text {
	var code *conceal.Text
	forms.MustParse(r, forms.Schema{
		"code": forms.Secret(&code),
	})
	return code
}

// getPendingToken returns the pending-login token carried by the request cookie
func getPendingToken(r *http.Request) (*conceal.Text, bool) {
	c, err := r.Cookie(cookies.Pending)
	if err != nil || c.Value == "" {
		return nil, false
	}
	return conceal.New(c.Value), true
}

// clearPendingCookie removes the pending-login cookie from the browser
func (h *loggingIn) clearPendingCookie() *http.Cookie {
	return &http.Cookie{
		Name:     cookies.Pending,
		Value:    "",
		Path:     "/login/verify",
		HttpOnly: true,
		MaxAge:   -1,
		SameSite: http.SameSiteStrictMode,
		Secure:   h.environment.NonLocal(),
	}
}
