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
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/ui"
	"github.com/shoenig/test/must"
)

func TestProfile_ServeHTTP_GET_not_logged_in(t *testing.T) {
	t.Parallel()

	handler := &profileHTTP{
		log:   ulog.New("test"),
		store: mockdb.Open(t),
		html:  ui.Load("profile.html"),
	}

	scache := mocks.NewSessions()
	ss := session(handler, scache)

	request := requestGet(t, "/profile", nil)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func TestProfile_ServeHTTP_GET_logged_in(t *testing.T) {
	t.Parallel()

	handler := &profileHTTP{
		log:   ulog.New("test"),
		store: mockdb.Open(t),
		html:  ui.Load("profile.html"),
	}

	scache := mocks.NewSessions()
	ss := session(handler, scache)
	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/profile", cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<div class="middle profile">`)
	must.StrContains(t, w.Body.String(), `_nobody`)
	must.StrContains(t, w.Body.String(), `<div class="value plan">free</div>`)
	must.StrContains(t, w.Body.String(), `0 / 256`)

	// the email address is displayed with an inline edit action
	must.StrContains(t, w.Body.String(), `nobody@onlylogins.invalid`)
	must.StrContains(t, w.Body.String(), `hx-get="/internal/email/edit"`)

	// a user without a paid subscription is sent to the deletion page
	must.StrContains(t, w.Body.String(), `href="/profile/delete"`)
	must.StrContains(t, w.Body.String(), `class="danger-zone-delete-btn"`)
	must.StrContains(t, w.Body.String(), `>Delete account</a>`)
	must.StrNotContains(t, w.Body.String(), `hx-delete="/internal/logout"`)

	// the login history action and target panel are present
	must.StrContains(t, w.Body.String(), `hx-get="/internal/profile/history"`)
	must.StrContains(t, w.Body.String(), `hx-trigger="click once"`)
	must.StrContains(t, w.Body.String(), `id="history-panel"`)
}

func TestProfile_ServeHTTP_GET_logged_in_with_documents(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	handler := &profileHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Load("profile.html"),
	}

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	// the sentinel user gets a default "miscellaneous" folder on creation
	_, derr := store.Documents().Create(ctx, &sitecontent.CreateDocumentRequest{
		User:   mocks.Nobody,
		Folder: "miscellaneous",
		Label:  "github",
		Slug:   "github",
	})
	must.NoError(t, derr)

	scache := mocks.NewSessions()
	ss := session(handler, scache)
	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/profile", cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `1 / 256`)
}

func TestProfile_ServeHTTP_GET_logged_in_patreon(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	handler := &profileHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Load("profile.html"),
	}

	uid := newTestUser(t, store, "patreon-user")
	setPatreonPlan(t, store, uid)

	scache := mocks.NewSessions()
	ss := session(handler, scache)
	cookie := ss.Sessions.Create(uid, 1*time.Minute)

	request := requestGet(t, "/profile", cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)

	body := w.Body.String()

	// a paid subscriber cannot delete their account yet
	must.StrNotContains(t, body, `href="/profile/delete"`)
	must.StrContains(t, body, `Your Patreon subscription must end before you can delete your account.`)
	must.StrContains(t, body, `href="/patreon"`)
}
