// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"net/http"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// verifyPassphrase confirms passphrase belongs to the given user. It returns
// database.ErrIncorrectCredentials on a wrong passphrase.
func verifyPassphrase(ctx scope.C, store database.Store, id users.Identity, passphrase *conceal.Text) error {
	profile, err := store.Users().Lookup(ctx, id)
	if err != nil {
		return err
	}

	_, _, cerr := store.Users().Check(ctx, &users.LoginRequest{
		Username:   profile.Username,
		Passphrase: passphrase,
	})
	if errors.Is(cerr, database.ErrIncorrectCredentials) {
		return database.ErrIncorrectCredentials
	}
	return cerr
}

// enrollToken returns the enrollment token carried by the request cookie
func enrollToken(r *http.Request) (*conceal.Text, bool) {
	c, err := r.Cookie(cookies.Enroll)
	if err != nil || c.Value == "" {
		return nil, false
	}
	return conceal.New(c.Value), true
}

// enrollCookie creates the short-lived cookie used to bridge the generation
// and then the confirmation of a newly enrolled second factor
func enrollCookie(token *conceal.Text, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     cookies.Enroll,
		Value:    token.Unveil(),
		Path:     "/internal/security",
		HttpOnly: true,
		MaxAge:   int(users.PendingEnrollmentTTL.Seconds()),
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
	}
}

// clearEnrollCookie removes the enrollment cookie from the browser
func clearEnrollCookie(secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     cookies.Enroll,
		Value:    "",
		Path:     "/internal/security",
		HttpOnly: true,
		MaxAge:   -1,
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
	}
}
