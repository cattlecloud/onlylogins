// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/users"
)

type accountHTMX struct {
	log     *ulog.Log
	store   database.Store
	session middles.Sessions[users.Identity]
}

func (h *accountHTMX) Path() string {
	return "/internal/logout"
}

func (h *accountHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *accountHTMX) Consumer() consumer {
	return component
}

func (h *accountHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *accountHTMX) post(_ scope.C, w http.ResponseWriter, r *http.Request) error {
	// if the user is logged in, expire the cookie and send them to homepage
	if sess := middles.GetSession[users.Identity](r); sess.Active() {
		h.log.T.Fmt("user %d is logging out", sess.Identity())
		expireSession(w, h.log, h.session, sess)
		return htmx.SetRedirect(w, "/")
	}

	// otherwise send them to the login page (how did they even get here?)
	http.Redirect(w, r, "/login", http.StatusTemporaryRedirect)
	return nil
}
