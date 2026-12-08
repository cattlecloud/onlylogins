// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func TestLastPassMigrate_ServeHTTP_LoggedOut(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate/lastpass", &lastpassMigrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate_lastpass.html"),
	})

	request := requestGet(t, "/tools/migrate/lastpass", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, "You must be logged in to migrate your data.")
	must.StrContains(t, body, `<form method="get" action="/login">`)
	must.StrContains(t, body, "Log in to migrate your data")
	must.StrNotContains(t, body, `<form method="post" action="/tools/migrate/lastpass">`)
}

func TestLastPassMigrate_ServeHTTP_LoggedIn(t *testing.T) {
	t.Parallel()

	_, routes, scache, _ := newLastPassMigrateHarness(t) //nolint:dogsled
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/tools/migrate/lastpass", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, `<form method="post" action="/tools/migrate/lastpass" enctype="multipart/form-data">`)
	must.StrContains(t, body, `name="overwrite"`)
	must.StrContains(t, body, "Overwrite conflicts")
	must.StrNotContains(t, body, "You must be logged in")
}

func TestLastPassMigrate_Post_NoSession(t *testing.T) {
	t.Parallel()

	_, routes, _, _ := newLastPassMigrateHarness(t) //nolint:dogsled

	request := requestPost(t, "/tools/migrate/lastpass", nil, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func newLastPassMigrateHarness(t *testing.T) (database.Store, *mux.Router, *mocks.Sessions, mocks.TestCypher) {
	t.Helper()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	scache := mocks.NewSessions()

	handler := &lastpassMigrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate_lastpass.html"),
	}

	routes := mux.NewRouter()
	routes.Handle("/tools/migrate/lastpass", session(handler, scache))

	return store, routes, scache, cypher
}

// lastpassCSV renders rows as a LastPass CSV export string.
func lastpassCSV(t *testing.T, rows [][]string) string {
	t.Helper()

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	must.NoError(t, writer.WriteAll(rows))
	writer.Flush()
	must.NoError(t, writer.Error())
	return buf.String()
}

func TestLastPassMigrate_Post_HappyPath(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newLastPassMigrateHarness(t)

	content := lastpassCSV(t, [][]string{
		{"url", "username", "password", "totp", "extra", "name", "grouping", "fav"},
		{"https://github.com", "shoenig", "s3cret!", "", "remember the milk", "github", "Work", "0"},
	})

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/lastpass", sessionCookie, cypher.Cookie(), content, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Migration complete")
	must.StrContains(t, body, `class="panel summary success"`)
	must.StrContains(t, body, "1</strong> folders created")
	must.StrContains(t, body, "1</strong> documents created")
	must.StrContains(t, body, "4</strong> values added")
	must.StrNotContains(t, body, "Some items were skipped.")

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	document, err := store.Documents().Get(ctx, &sitecontent.GetDocumentRequest{
		User:     mocks.Nobody,
		Folder:   "work",
		Document: "github",
	})
	must.NoError(t, err)
	must.Eq(t, "github", document.Label)

	must.SliceLen(t, 1, document.Weblinks)
	must.Eq(t, "https://github.com", document.Weblinks[0].Unlock(cypher.Cypher()))

	must.SliceLen(t, 1, document.Usernames)
	must.Eq(t, "shoenig", document.Usernames[0].Unlock(cypher.Cypher()))

	must.SliceLen(t, 1, document.Passwords)
	must.Eq(t, "s3cret!", document.Passwords[0].Unlock(cypher.Cypher()))

	must.SliceLen(t, 0, document.Keyvals)

	must.NotNil(t, document.Note)
	must.Eq(t, "remember the milk", document.Note.Unlock(cypher.Cypher()))
}

func TestLastPassMigrate_Post_SkippedCounters(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newLastPassMigrateHarness(t)

	content := lastpassCSV(t, [][]string{
		{"url", "username", "password", "totp", "extra", "name", "grouping", "fav"},
		{"http://sn", "", "", "", "NoteType:Credit Card\nNumber:1234", "visa", "", "0"},
		{"http://sn", "", "", "", "NoteType:Address\nCity:Springfield", "home", "", "0"},
		{"http://sn", "", "", "", "NoteType:Bank Account\nRouting Number:123", "bank", "", "0"},
		{"https://example.com", "shoenig", "s3cret!", "JBSWY3DPEHPK3PXP", "", "example", "Work", "0"},
	})

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/lastpass", sessionCookie, cypher.Cookie(), content, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Migration complete")
	must.StrContains(t, body, "Some items were skipped.")
	must.StrContains(t, body, "1</strong> cards")
	must.StrContains(t, body, "1</strong> identities")
	must.StrContains(t, body, "1</strong> other secure notes")
	must.StrContains(t, body, "1</strong> TOTP secrets")
	must.StrContains(t, body, "1</strong> documents created")
}

func TestLastPassMigrate_Post_Malformed(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newLastPassMigrateHarness(t)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/lastpass", sessionCookie, cypher.Cookie(), "", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "unable to read LastPass export")
	must.StrNotContains(t, w.Body.String(), "Migration complete")
}
