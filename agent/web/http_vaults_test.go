// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func newVaultsHandler(t *testing.T, store database.Store) *vaultsHTTP {
	t.Helper()

	return &vaultsHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("vaults.html"),
	}
}

func TestVaults_Get_Empty(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	handler := newVaultsHandler(t, store)
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults", ss).Methods(http.MethodGet, http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/vaults", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle vaults">`)
	must.StrContains(t, body, "<h1>Vaults</h1>")
	must.StrContains(t, body, "<h2>Create new vault</h2>")
	must.StrContains(t, body, "Create vault")
	must.StrContains(t, body, "No vaults yet")
	must.StrNotContains(t, body, `class="vaults-list-items"`)
}

func TestVaults_Get_WithVaults(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := newVaultsHandler(t, store)
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults", ss).Methods(http.MethodGet, http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/vaults", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `href="/vaults/`+string(uid)+`"`)
	must.StrContains(t, body, "Family")
	must.StrContains(t, body, ">owner<")
	must.StrContains(t, body, `class="vaults-list-items"`)
	must.StrNotContains(t, body, "No vaults yet")
}

func TestVaults_Post_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()

	handler := newVaultsHandler(t, store)
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults", ss).Methods(http.MethodGet, http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults", cookie, url.Values{
		"label": {"Family"},
	})
	request.AddCookie(cypher.Cookie())

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)

	// the redirect targets the newly created vault's detail page
	list, err := store.Vaults().List(t.Context(), mocks.Nobody)
	must.NoError(t, err)
	must.Len(t, 1, list)
	must.Eq(t, "/vaults/"+string(list[0].UID), w.Header().Get("HX-Redirect"))
	must.Eq(t, "Family", list[0].Label)
}

func TestVaults_Post_Create_BadLabel(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()

	handler := newVaultsHandler(t, store)
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults", ss).Methods(http.MethodGet, http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults", cookie, url.Values{
		"label": {"!!!"},
	})
	request.AddCookie(cypher.Cookie())

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	// problem() renders the OOB error span at StatusOK
	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="error" hx-swap-oob="true">`)
	must.StrContains(t, w.Body.String(), "label must contain at least one letter or number")

	count, err := store.Vaults().Count(t.Context())
	must.NoError(t, err)
	must.Zero(t, count)
}

func TestVaults_Post_Create_MissingCypher(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)

	handler := newVaultsHandler(t, store)
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults", ss).Methods(http.MethodGet, http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	// intentionally no encryption cookie
	request := requestPost(t, "/vaults", cookie, url.Values{
		"label": {"Family"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/login", w.Header().Get("HX-Redirect"))
}

func TestVaults_ServeHTTP_NavLinks(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	handler := newVaultsHandler(t, store)
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults", ss).Methods(http.MethodGet, http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/vaults", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<a href="/vaults">Vaults</a>`)
	must.StrContains(t, body, `<a href="/tools">Tools</a>`)
	must.StrNotContains(t, body, `<a href="/share">Share</a>`)
}
