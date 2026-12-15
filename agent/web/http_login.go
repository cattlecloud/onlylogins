// Copyright (c) 2026 CattleCloud LLC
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
	"cattlecloud.net/onlylogins/pkg/fingerprint"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/pwned"
	"cattlecloud.net/onlylogins/pkg/sessions"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/pkg/tokens"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/VictoriaMetrics/metrics"
	"github.com/shoenig/go-conceal"
)

// fingerprintTTL expires the browser cookie for detecting new devices
const fingerprintTTL = (24 * time.Hour) * 365 // 1 year

// loggingIn is common between verifying the passphrase and doing the 2FA
// steps of the login flow
type loggingIn struct {
	log         *ulog.Log
	store       database.Store
	session     middles.Sessions[users.Identity]
	environment runtime.Environment
	metrics     *metrics.Set
	emails      *emails.Queue
	composer    *messages.Composer
	limiter     *ratelimit.Limiter
	logins      *tokens.Store[users.PendingLogin]
}

type loginHTTP struct {
	loggingIn
	html  *template.Template
	pwned pwned.Checker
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
	}

	// the passphrase is correct; determine whether a second factor is required
	factors, ferr := h.store.Factors(encrypt.New(key)).Secrets(ctx, id)
	if ferr != nil {
		go func() { h.audit(request, false) }()
		return abort(h.log, w, ferr)
	}

	if len(factors) == 0 {
		// no second factor enrolled; login completes immediately
		go func() { h.audit(request, true) }()
		return h.completeLogin(ctx, w, r, id, key, request)
	}

	// stash the derived key in process memory until the second factor clears
	token := h.logins.Put(users.PendingLogin{ID: id, Username: request.Username, Key: key})
	http.SetCookie(w, h.pendingCookie(token))

	// send the user to the second-factor challenge
	return htmx.SetRedirect(w, "/login/verify")
}

// completeLogin issues the encryption and session cookies, records the device,
// and redirects the user to the homepage
func (h *loggingIn) completeLogin(
	ctx scope.C,
	w http.ResponseWriter,
	r *http.Request,
	id users.Identity,
	key *conceal.Bytes,
	request *users.LoginRequest,
) error {
	// set the key cookie
	http.SetCookie(w, h.cookie(key))

	// set the session cookie
	http.SetCookie(w, h.session.Create(id, sessions.IdleTimeout))

	// detect if the device has been seen before
	h.device(ctx, w, r, id, request)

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

	// reject passphrases known to have appeared in a data breach
	if h.pwned.Check(request.Passphrase) {
		return problem(w, ErrPassphraseLeak)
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

	// set the fingerprint cookie
	h.fingerprint(ctx, w, r, userID)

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

func (h *loggingIn) cookie(key *conceal.Bytes) *http.Cookie {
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

// pendingCookie creates the short-lived cookie bridging the passphrase and
// second-factor steps of a login.
func (h *loggingIn) pendingCookie(token *conceal.Text) *http.Cookie {
	return &http.Cookie{
		Name:     cookies.Pending,
		Value:    token.Unveil(),
		Path:     "/login/verify",
		HttpOnly: true,
		MaxAge:   int(users.PendingLoginTTL.Seconds()),
		SameSite: http.SameSiteStrictMode,
		Secure:   h.environment.NonLocal(),
	}
}

// device tracks the client as a known device after a successful login
//
// a device is considered new if there is no matching cookie (primary) or
// fingerprint (fallback), in which case an email is sent notifying the user
// about the use of a new device on their account
func (h *loggingIn) device(ctx scope.C, w http.ResponseWriter, r *http.Request, id users.Identity, request *users.LoginRequest) {
	description, canonical := format.DeviceFingerprint(request.UserAgent)
	fp := fingerprint.Hash(canonical)

	// known device: the browser still carries the cookie
	if c, err := r.Cookie(cookies.Fingerprint); err == nil {
		hash := fingerprint.Hash(c.Value)
		if found, err := h.store.Devices().ByCookie(ctx, id, hash); err == nil {
			_ = h.store.Devices().Touch(ctx, id, found, hash, fp, description)
			http.SetCookie(w, h.fingerprintCookie(c.Value))
			return
		}
	}

	// known device: cookies were cleared; but recognized by fingerprint
	if found, err := h.store.Devices().ByFingerprint(ctx, id, fp); err == nil {
		value := fingerprint.New()
		hash := fingerprint.Hash(value)
		_ = h.store.Devices().Touch(ctx, id, found, hash, fp, description)
		http.SetCookie(w, h.fingerprintCookie(value))
		return
	}

	// unknown device: record it and notify the user
	value := fingerprint.New()
	_ = h.store.Devices().Insert(ctx, id, fingerprint.Hash(value), fp, description)
	http.SetCookie(w, h.fingerprintCookie(value))
	h.notifyAboutDevice(ctx, id, description)
}

// fingerprint records the device used to sign up as a known device
func (h *loginHTTP) fingerprint(ctx scope.C, w http.ResponseWriter, r *http.Request, id users.Identity) {
	ua := webtools.Origins(r).UserAgent.String
	description, canonical := format.DeviceFingerprint(ua)
	value := fingerprint.New()
	_ = h.store.Devices().Insert(
		ctx, id,
		fingerprint.Hash(value),
		fingerprint.Hash(canonical),
		description,
	)
	http.SetCookie(w, h.fingerprintCookie(value))
}

// fingerprintCookie creates the cookie used for detecting unseen devices
func (h *loggingIn) fingerprintCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name:     cookies.Fingerprint,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   int(fingerprintTTL.Seconds()),
		SameSite: http.SameSiteStrictMode,
		Secure:   h.environment.NonLocal(),
	}
}

// notifyAboutDevice submits a notification about the never-before-seen device
// that just signed in
func (h *loggingIn) notifyAboutDevice(ctx scope.C, id users.Identity, description string) {
	profile, err := h.store.Users().Lookup(ctx, id)
	if err != nil || !profile.Notifications {
		return
	}
	h.emails.Submit(h.composer.NewDevice(profile.Email, description, time.Now()))
}

func (h *loggingIn) audit(request *users.LoginRequest, success bool) {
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
func (h *loggingIn) count(metric string) {
	h.metrics.GetOrCreateCounter(metric).Inc()
}
