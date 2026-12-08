// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"archive/zip"
	"bytes"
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
	"cattlecloud.net/onlylogins/pkg/migrations/onepassword"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func Test1PasswordMigrate_ServeHTTP_LoggedOut(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate/1password", &onepasswordMigrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate_onepassword.html"),
	})

	request := requestGet(t, "/tools/migrate/1password", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, "You must be logged in to migrate your data.")
	must.StrContains(t, body, `<form method="get" action="/login">`)
	must.StrContains(t, body, "Log in to migrate your data")
	must.StrNotContains(t, body, `<form method="post" action="/tools/migrate/1password">`)
}

func Test1PasswordMigrate_ServeHTTP_LoggedIn(t *testing.T) {
	t.Parallel()

	_, routes, scache, _ := new1PasswordMigrateHarness(t) //nolint:dogsled
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/tools/migrate/1password", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, `<form method="post" action="/tools/migrate/1password" enctype="multipart/form-data">`)
	must.StrContains(t, body, `name="overwrite"`)
	must.StrContains(t, body, "Overwrite conflicts")
	must.StrNotContains(t, body, "You must be logged in")
}

func Test1PasswordMigrate_Post_NoSession(t *testing.T) {
	t.Parallel()

	_, routes, _, _ := new1PasswordMigrateHarness(t) //nolint:dogsled

	request := requestPost(t, "/tools/migrate/1password", nil, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func new1PasswordMigrateHarness(t *testing.T) (database.Store, *mux.Router, *mocks.Sessions, mocks.TestCypher) {
	t.Helper()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	scache := mocks.NewSessions()

	handler := &onepasswordMigrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate_onepassword.html"),
	}

	routes := mux.NewRouter()
	routes.Handle("/tools/migrate/1password", session(handler, scache))

	return store, routes, scache, cypher
}

// onePassword1PUX renders an export as a 1PUX archive (ZIP containing an
// export.data entry).
func onePassword1PUX(t *testing.T, export onepassword.Export) string {
	t.Helper()

	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)

	entry, err := writer.Create("export.data")
	must.NoError(t, err)
	must.NoError(t, json.NewEncoder(entry).Encode(export))
	must.NoError(t, writer.Close())

	return buf.String()
}

func Test1PasswordMigrate_Post_HappyPath(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := new1PasswordMigrateHarness(t)

	content := onePassword1PUX(t, onepassword.Export{
		Accounts: []onepassword.Account{
			{
				Vaults: []onepassword.Vault{
					{
						Attrs: onepassword.VaultAttrs{Name: "Work"},
						Items: []onepassword.Item{
							{
								CategoryUUID: "001",
								State:        "active",
								Overview: onepassword.Overview{
									Title: "github",
									URLs:  []onepassword.URL{{URL: "https://github.com"}},
								},
								Details: onepassword.Details{
									LoginFields: []onepassword.LoginField{
										{Value: "shoenig", Name: "username", Designation: "username"},
										{Value: "s3cret!", Name: "password", Designation: "password"},
									},
									NotesPlain: "remember the milk",
								},
							},
						},
					},
				},
			},
		},
	})

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/1password", sessionCookie, cypher.Cookie(), content, nil)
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

func Test1PasswordMigrate_Post_SkippedCounters(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := new1PasswordMigrateHarness(t)

	content := onePassword1PUX(t, onepassword.Export{
		Accounts: []onepassword.Account{
			{
				Vaults: []onepassword.Vault{
					{
						Attrs: onepassword.VaultAttrs{Name: "Work"},
						Items: []onepassword.Item{
							{CategoryUUID: "002", State: "active", Overview: onepassword.Overview{Title: "visa"}},
							{CategoryUUID: "004", State: "active", Overview: onepassword.Overview{Title: "identity"}},
							{CategoryUUID: "006", State: "active", Overview: onepassword.Overview{Title: "doc"}},
							{CategoryUUID: "099", State: "active", Overview: onepassword.Overview{Title: "router"}},
							{CategoryUUID: "001", State: "archived", Overview: onepassword.Overview{Title: "old"}},
							{
								CategoryUUID: "001",
								State:        "active",
								Overview: onepassword.Overview{
									Title: "github",
								},
								Details: onepassword.Details{
									LoginFields: []onepassword.LoginField{
										{Value: "shoenig", Name: "username", Designation: "username"},
										{Value: "s3cret!", Name: "password", Designation: "password"},
										{Value: "JBSWY3DPEHPK3PXP", Name: "one-time password"},
									},
									PasswordHistory: []onepassword.PasswordEntry{
										{Value: "old1"},
										{Value: "old2"},
									},
								},
							},
						},
					},
				},
			},
		},
	})

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/1password", sessionCookie, cypher.Cookie(), content, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Migration complete")
	must.StrContains(t, body, "Some items were skipped.")
	must.StrContains(t, body, "1</strong> cards")
	must.StrContains(t, body, "1</strong> identities")
	must.StrContains(t, body, "1</strong> documents")
	must.StrContains(t, body, "1</strong> other item types")
	must.StrContains(t, body, "1</strong> TOTP secrets")
	must.StrContains(t, body, "2</strong> password history entries")
	must.StrContains(t, body, "1</strong> archived items")
	must.StrContains(t, body, "1</strong> documents created")
}

func Test1PasswordMigrate_Post_Malformed(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := new1PasswordMigrateHarness(t)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/1password", sessionCookie, cypher.Cookie(), "not a zip file", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "unable to read 1Password export")
	must.StrNotContains(t, w.Body.String(), "Migration complete")
}

func Test1PasswordMigrate_Post_MissingExportData(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := new1PasswordMigrateHarness(t)

	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	_, err := writer.Create("export.attributes")
	must.NoError(t, err)
	must.NoError(t, writer.Close())

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/migrate/1password", sessionCookie, cypher.Cookie(), buf.String(), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "export.data not found")
	must.StrNotContains(t, w.Body.String(), "Migration complete")
}
