// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/ratelimit"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sessions"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/VictoriaMetrics/metrics"
	"github.com/shoenig/go-conceal"
)

type loginHTTP struct {
	log         *ulog.Log
	store       database.Store
	session     middles.Sessions[users.Identity]
	environment runtime.Environment
	html        *template.Template
	metrics     *metrics.Set
	emails      *emails.Queue
	composer    *messages.Composer
	limiter     *ratelimit.Limiter
}

func (h *loginHTTP) Path() string {
	return "/login"
}

func (h *loginHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost, http.MethodPut}
}

func (h *loginHTTP) Metric() string {
	return "login"
}

func (h *loginHTTP) Consumer() consumer {
	return normal
}

func (h *loginHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *loginHTTP) get(_ scope.C, w http.ResponseWriter, _ *http.Request) error {
	type page struct {
		Canonical template.URL
	}

	content := &page{
		Canonical: h.environment.Canonical("%s", h.Path()),
	}

	// render the login page
	if err := h.html.Execute(w, content); err != nil {
		return fmt.Errorf("unable to render login page: %w", err)
	}

	return nil
}

// put handles new signups
func (h *loginHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	switch r.URL.Query().Get("do") {
	case "login":
		return h.login(ctx, w, r)
	case "create":
		return h.signup(ctx, w, r)
	}

	return errors.New("no such login action")
}

func (*loginHTTP) signupFields(r *http.Request) *users.CreateUserRequest {
	var email, username string
	var passphrase, confirm *conceal.Text
	var notifications, spam bool
	forms.MustParse(r, forms.Schema{
		"signup-email":      forms.String(&email),
		"signup-username":   forms.String(&username),
		"signup-passphrase": forms.Secret(&passphrase),
		"signup-confirm":    forms.Secret(&confirm),
		"notifications":     forms.BoolOr(&notifications, false),
		"marketing":         forms.BoolOr(&spam, false),
	})

	return &users.CreateUserRequest{
		Email:         email,
		Username:      username,
		Passphrase:    passphrase,
		Confirm:       confirm,
		Notifications: notifications,
		Marketing:     spam,
	}
}

func (*loginHTTP) loginFields(r *http.Request) *users.LoginRequest {
	var username string
	var passphrase *conceal.Text
	forms.MustParse(r, forms.Schema{
		"username":   forms.String(&username),
		"passphrase": forms.Secret(&passphrase),
	})
	o := webtools.Origins(r)
	return &users.LoginRequest{
		Username:   username,
		Passphrase: passphrase,
		UserAgent:  o.UserAgent.String,
		IP:         o.From(),
	}
}

func (h *loginHTTP) login(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	request := h.loginFields(r)

	// reject abusive bursts before doing any expensive work
	if !h.limiter.Allow(request.IP) {
		h.count("ol_logins_limited_total")
		return problem(w, ErrManyAttempts)
	}

	if err := request.Validate(); err != nil {
		go func() { h.audit(request, false) }()
		return problem(w, err)
	}

	// verify the passphrase and recover the derived key
	id, key, cerr := h.store.Users().Check(ctx, request)
	switch {
	case errors.Is(cerr, database.ErrUserNotFound):
		// no such user; count the username-probing attempt
		h.count("ol_logins_bogus_total")
		// respond with the generic "incorrect credentials" message so
		// usernames cannot be enumerated from the response
		return problem(w, database.ErrIncorrectCredentials)
	case cerr != nil:
		go func() { h.audit(request, false) }()
		return problem(w, cerr)
	default:
		go func() { h.audit(request, true) }()
	}

	// set the key cookie
	http.SetCookie(w, h.cookie(key))

	// set the session cookie
	http.SetCookie(w, h.session.Create(id, sessions.IdleTimeout))

	// send user to the homepage
	return htmx.SetRedirect(w, "/")
}

func (h *loginHTTP) signup(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	request := h.signupFields(r)

	// generate the per-user salt
	request.Salt = encrypt.Salt()

	// ensure the request contains valid parameters
	if err := request.Validate(); err != nil {
		return problem(w, err)
	}

	// derive the encryption key for the user
	key := encrypt.DeriveKey(request.Passphrase, request.Salt)
	verifier := encrypt.MakeVerifier(key)

	// insert the newly created user into the database
	userID, uerr := h.store.Users().Create(ctx, request, verifier)
	if errors.Is(uerr, database.ErrUsernameTaken) {
		return problem(w, database.ErrUsernameTaken)
	} else if uerr != nil {
		return problem(w, uerr)
	}

	// set the encryption cookie
	http.SetCookie(w, h.cookie(key))

	// set the session cookie
	http.SetCookie(w, h.session.Create(userID, sessions.IdleTimeout))

	// send a signup welcome email
	h.email(request)

	// count the new signup
	h.count("ol_signups_total")

	// send user to the homepage
	return htmx.SetRedirect(w, "/")
}

func (h *loginHTTP) email(r *users.CreateUserRequest) {
	if !r.Notifications {
		return
	}

	h.emails.Submit(h.composer.Signup(r.Email))
}

func (h *loginHTTP) cookie(key *conceal.Bytes) *http.Cookie {
	return &http.Cookie{
		Name:     "onlylogins-encryption",
		Value:    base64.StdEncoding.EncodeToString(key.Unveil()),
		Path:     "/",
		HttpOnly: true,
		Expires:  time.Now().Add(sessions.IdleTimeout),
		SameSite: http.SameSiteStrictMode,
		Secure:   h.environment.NonLocal(),
	}
}

func (h *loginHTTP) audit(request *users.LoginRequest, success bool) {
	if success {
		h.count("ol_logins_success_total")
	} else {
		h.count("ol_logins_failure_total")
	}

	ctx, cancel := scope.TTL(3 * time.Second)
	defer cancel()
	_ = h.store.Audit().Record(ctx, request, success)
}

// count increments the named counter metric.
func (h *loginHTTP) count(metric string) {
	h.metrics.GetOrCreateCounter(metric).Inc()
}
