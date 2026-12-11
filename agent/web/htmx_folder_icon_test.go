// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func newChangeFolderIconRouter(t *testing.T, store database.Store) (*mux.Router, *mocks.Sessions) {
	t.Helper()

	scache := mocks.NewSessions()
	router := mux.NewRouter()
	router.Handle((&changeFolderIconHTMX{}).Path(), &changeFolderIconHTMX{
		log:   ulog.New("test"),
		store: store,
	})

	return router, scache
}

func TestChangeFolderIconHTMX_HappyPath(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	createTestFolder(t, store, "work", "work")

	router, scache := newChangeFolderIconRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	r := requestPost(t, "/internal/folder/icon/work", cookie, url.Values{
		"icon": {"12"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.Eq(t, "none", w.Header().Get("HX-Reswap"))
	body := w.Body.String()
	must.StrContains(t, body, `id="folder-head-icon"`)
	must.StrContains(t, body, `class="folder-head-icon"`)
	must.StrContains(t, body, `src="/ui/images/branch.svg"`) // icon 12, absolute path

	// the folder now has the new icon
	ctx, cancel := scope.TTL(testwait)
	defer cancel()
	folder, err := store.Folders().Get(ctx, mocks.Nobody, "work")
	must.NoError(t, err)
	must.Eq(t, sitecontent.Icon(12), folder.Icon)
}

func TestChangeFolderIconHTMX_NoSession(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newChangeFolderIconRouter(t, store)
	ss := session(router, scache)

	r := requestPost(t, "/internal/folder/icon/work", nil, url.Values{
		"icon": {"12"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/login", w.Header().Get("HX-Redirect"))
}

func TestChangeFolderIconHTMX_BadIcon(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	createTestFolder(t, store, "work", "work")

	router, scache := newChangeFolderIconRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	r := requestPost(t, "/internal/folder/icon/work", cookie, url.Values{
		"icon": {"99"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `<span id="change-icon-error" class="error" hx-swap-oob="true">`)
	must.StrContains(t, body, "icon must be between 0 and 17")

	// the folder is untouched
	ctx, cancel := scope.TTL(testwait)
	defer cancel()
	folder, err := store.Folders().Get(ctx, mocks.Nobody, "work")
	must.NoError(t, err)
	must.Eq(t, sitecontent.Icon(0), folder.Icon)
}

func TestChangeFolderIconHTMX_ProtectedFolder(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newChangeFolderIconRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	r := requestPost(t, "/internal/folder/icon/miscellaneous", cookie, url.Values{
		"icon": {"3"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusInternalServerError, w.Code)
	must.Eq(t, "unable to process request", w.Body.String())
}

func TestChangeFolderIconHTMX_NotFound(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newChangeFolderIconRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	r := requestPost(t, "/internal/folder/icon/no-such-folder", cookie, url.Values{
		"icon": {"3"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusInternalServerError, w.Code)
	must.Eq(t, "unable to process request", w.Body.String())
}
