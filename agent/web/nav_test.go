// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/hashicorp/go-set/v3"
	"github.com/shoenig/test/must"
)

// promoteToAdmin grants the given user account the admin standing, which is
// the same thing the council does during startup for configured admins.
func promoteToAdmin(t *testing.T, store database.Store, uid users.Identity) {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	err := store.Admin().Sync(ctx, set.From([]users.Identity{uid}), set.New[users.Identity](0))
	must.NoError(t, err)
}

// navFor renders the profile page, which includes the site navbar, using the
// given user identity; the returned body is the full HTML document.
func navFor(t *testing.T, store database.Store, uid users.Identity) string {
	t.Helper()

	handler := &profileHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Load("profile.html"),
	}

	scache := mocks.NewSessions()
	ss := session(handler, scache)
	cookie := ss.Sessions.Create(uid, 1*time.Minute)

	request := requestGet(t, "/profile", cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)

	return w.Body.String()
}

func TestNav_moderate_link_for_admin(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	uid := newTestUser(t, store, "admin-user")
	promoteToAdmin(t, store, uid)

	body := navFor(t, store, uid)

	must.StrContains(t, body, `href="/moderate"`)
	must.StrContains(t, body, `>Moderation</a>`)
}

func TestNav_no_moderate_link_for_normal_user(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	uid := newTestUser(t, store, "normal-user")

	body := navFor(t, store, uid)

	must.StrNotContains(t, body, `href="/moderate"`)
}

func TestNav_no_moderate_link_for_anonymous_user(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	handler := &profileHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Load("profile.html"),
	}

	scache := mocks.NewSessions()
	ss := session(handler, scache)

	request := requestGet(t, "/profile", nil)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.StrNotContains(t, w.Body.String(), `href="/moderate"`)
}
