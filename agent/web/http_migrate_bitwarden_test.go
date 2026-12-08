// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/migrations/bitwarden"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func TestBitwardenMigrate_ServeHTTP_LoggedOut(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate/bitwarden", &bitwardenMigrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate_bitwarden.html"),
	})

	request := requestGet(t, "/tools/migrate/bitwarden", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, "You must be logged in to migrate your data.")
	must.StrContains(t, body, `<form method="get" action="/login">`)
	must.StrContains(t, body, "Log in to migrate your data")
	must.StrNotContains(t, body, `<form method="post" action="/tools/migrate/bitwarden">`)
}

func TestBitwardenMigrate_ServeHTTP_LoggedIn(t *testing.T) {
	t.Parallel()

	_, routes, scache, _ := newBitwardenMigrateHarness(t) //nolint:dogsled
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/tools/migrate/bitwarden", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, `<form method="post" action="/tools/migrate/bitwarden" enctype="multipart/form-data">`)
	must.StrContains(t, body, `name="overwrite"`)
	must.StrContains(t, body, "Overwrite conflicts")
	must.StrNotContains(t, body, "You must be logged in")
}

func TestBitwardenMigrate_Post_NoSession(t *testing.T) {
	t.Parallel()

	_, routes, _, _ := newBitwardenMigrateHarness(t) //nolint:dogsled

	request := requestPost(t, "/tools/migrate/bitwarden", nil, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func newBitwardenMigrateHarness(t *testing.T) (database.Store, *mux.Router, *mocks.Sessions, mocks.TestCypher) {
	t.Helper()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	scache := mocks.NewSessions()

	handler := &bitwardenMigrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate_bitwarden.html"),
	}

	routes := mux.NewRouter()
	routes.Handle("/tools/migrate/bitwarden", session(handler, scache))

	return store, routes, scache, cypher
}

func TestBitwardenMigrate_Post_HappyPath(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newBitwardenMigrateHarness(t)

	payload, err := json.Marshal(&bitwarden.Export{
		Folders: []bitwarden.Folder{{ID: "f1", Name: "Work"}},
		Items: []bitwarden.Item{
			{
				Type:     1,
				FolderID: "f1",
				Name:     "github",
				Notes:    "remember the milk",
				Login: &bitwarden.Login{
					URIs:     []bitwarden.URI{{URI: "https://github.com"}},
					Username: "shoenig",
					Password: "s3cret!",
					TOTP:     "JBSWY3DPEHPK3PXP",
				},
			},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/bitwarden", sessionCookie, cypher.Cookie(), string(payload), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Migration complete")
	must.StrContains(t, body, `class="panel summary success"`)
	must.StrContains(t, body, "1</strong> folders created")
	must.StrContains(t, body, "1</strong> documents created")
	must.StrContains(t, body, "5</strong> values added")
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

	must.SliceLen(t, 1, document.Keyvals)
	must.Eq(t, "totp", document.Keyvals[0].K.Unveil())
	must.Eq(t, "JBSWY3DPEHPK3PXP", document.Keyvals[0].Unlock(cypher.Cypher()))

	must.NotNil(t, document.Note)
	must.Eq(t, "remember the milk", document.Note.Unlock(cypher.Cypher()))
}

func TestBitwardenMigrate_Post_SkippedCounters(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newBitwardenMigrateHarness(t)

	payload, err := json.Marshal(&bitwarden.Export{
		Items: []bitwarden.Item{
			{Type: 3, Name: "visa"},
			{Type: 4, Name: "identity"},
			{
				Type: 1,
				Name: "github",
				Login: &bitwarden.Login{
					Username: "shoenig",
					Password: "s3cret!",
					Fido2Credentials: []bitwarden.Fido2Credential{
						{CredentialID: "a"},
						{CredentialID: "b"},
					},
				},
				Fields: []bitwarden.Field{
					{Type: 0, Name: "recovery", Value: "code"},
					{Type: 2, Name: "checked", Value: "true"},
					{Type: 3, Name: "linked", Value: "other"},
				},
				PasswordHistory: []bitwarden.PasswordHistory{
					{Password: "old1"},
					{Password: "old2"},
					{Password: "old3"},
				},
			},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/bitwarden", sessionCookie, cypher.Cookie(), string(payload), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Migration complete")
	must.StrContains(t, body, "Some items were skipped.")
	must.StrContains(t, body, "1</strong> cards")
	must.StrContains(t, body, "1</strong> identities")
	must.StrContains(t, body, "2</strong> passkeys")
	must.StrContains(t, body, "3</strong> password history entries")
	must.StrContains(t, body, "1</strong> boolean fields")
	must.StrContains(t, body, "1</strong> linked fields")

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	document, err := store.Documents().Get(ctx, &sitecontent.GetDocumentRequest{
		User:     mocks.Nobody,
		Folder:   "bitwarden",
		Document: "github",
	})
	must.NoError(t, err)
	must.SliceLen(t, 1, document.Keyvals)
	must.Eq(t, "recovery", document.Keyvals[0].K.Unveil())
	must.Eq(t, "code", document.Keyvals[0].Unlock(cypher.Cypher()))
}

func TestBitwardenMigrate_Post_Encrypted(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newBitwardenMigrateHarness(t)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/bitwarden", sessionCookie, cypher.Cookie(), `{"encrypted":true}`, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "encrypted Bitwarden exports are not supported")
	must.StrNotContains(t, w.Body.String(), "Migration complete")
}

func TestBitwardenMigrate_Post_Malformed(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newBitwardenMigrateHarness(t)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/bitwarden", sessionCookie, cypher.Cookie(), "not [[ valid json {{{", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "unable to read Bitwarden export")
}
