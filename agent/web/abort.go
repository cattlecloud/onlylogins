// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/onlylogins/database"
)

var (
	ErrPageProblem    = errors.New("problem loading page")
	ErrMissingCypher  = errors.New("no encryption key cookie")
	ErrInvalidCypher  = errors.New("invalid encryption key cookie")
	ErrManyAttempts   = errors.New("too many attempts; try again later")
	ErrPassphraseLeak = errors.New("passphrase in a known data breach")
)

func login(log *ulog.Log, w http.ResponseWriter, r *http.Request) error {
	log.T.Fmt("redirecting user to login page")
	http.Redirect(w, r, "/login", http.StatusTemporaryRedirect)
	return nil
}

func abort(log *ulog.Log, w http.ResponseWriter, err error) error {
	log.E.Fmt("aborting request: %v", err)
	webtools.SetContentType(w, webtools.ContentTypeText)
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = io.WriteString(w, "unable to process request")
	return errors.Join(ErrPageProblem, err)
}

func deny(log *ulog.Log, w http.ResponseWriter, err error) error {
	log.W.Fmt("blocking request: %v", err)
	webtools.SetContentType(w, webtools.ContentTypeText)
	w.WriteHeader(http.StatusForbidden)
	_, _ = io.WriteString(w, "potentially malicious request denied")
	return nil
}

func conflict(log *ulog.Log, w http.ResponseWriter, err error) error {
	log.W.Fmt("conflicting request: %v", err)
	webtools.SetContentType(w, webtools.ContentTypeText)
	w.WriteHeader(http.StatusConflict)
	_, _ = io.WriteString(w, "request not possible due to conflict")
	return nil
}

func lost(log *ulog.Log, w http.ResponseWriter, r *http.Request) error {
	log.W.Fmt("request of page that does not exist %q", r.URL.Path)
	webtools.SetContentType(w, webtools.ContentTypeText)
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, "page not found")
	return nil
}

func redirect(w http.ResponseWriter, r *http.Request, to string, status int) error {
	http.Redirect(w, r, to, status)
	return nil
}

// problem sets the <id:error> element with the content of err.
//
// it also explicitly sets no-swap, so that the htmx component originating
// the request is left alone; i.e. retaining the problematic input
func problem(w http.ResponseWriter, err error) error {
	// leave the form content in place
	_ = htmx.SetNoSwap(w)

	// set the active error message; out of bounds update
	return htmx.Write(w,
		&htmx.Component{
			HTML:   `<span id="error" hx-swap-oob="true">{{.}}</span>`,
			Fields: err.Error(),
		},
	)
}

// xproblem is like problem but renders the error element with a caller-chosen
// id, so pages with multiple forms can target their own error slot.
func xproblem(w http.ResponseWriter, err error, id string) error {
	// leave the form content in place
	_ = htmx.SetNoSwap(w)

	// set the active error message; out of bounds update
	return htmx.Write(w,
		&htmx.Component{
			HTML:   `<span id="` + id + `" class="error" hx-swap-oob="true">{{.}}</span>`,
			Fields: err.Error(),
		},
	)
}

// quota maps a database store error to an inline message
func quota(log *ulog.Log, w http.ResponseWriter, err error, noun string) error {
	switch {
	case errors.Is(err, database.ErrAccountStatus):
		return problem(w, errors.New("your account is not in good standing"))
	case errors.Is(err, database.ErrQuotaExceeded):
		return problem(w, errors.New("you have reached your plan's document limit"))
	case errors.Is(err, database.ErrItemLimit):
		return problem(w, fmt.Errorf("this document can hold at most %d %s", database.ItemLimit, noun))
	default:
		return abort(log, w, err)
	}
}
