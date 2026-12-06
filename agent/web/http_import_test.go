// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"bytes"
	"mime/multipart"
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
	"cattlecloud.net/onlylogins/ui"
	"github.com/BurntSushi/toml"
	"github.com/gorilla/mux"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

func TestImport_ServeHTTP_LoggedOut(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/import", &importHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("import.html"),
	})

	request := requestGet(t, "/tools/import", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, "You must be logged in to import your data.")
	must.StrContains(t, body, `<form method="get" action="/login">`)
	must.StrContains(t, body, `Log in to import your data`)
	must.StrNotContains(t, body, `<form method="post" action="/tools/import">`)
}

func TestImport_ServeHTTP_LoggedIn(t *testing.T) {
	t.Parallel()

	_, routes, scache, _ := newImportHarness(t)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/tools/import", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle import">`)
	must.StrContains(t, body, `<form method="post" action="/tools/import" enctype="multipart/form-data">`)
	must.StrContains(t, body, `name="overwrite"`)
	must.StrContains(t, body, `Overwrite conflicts`)
	must.StrContains(t, body, `name="different-account"`)
	must.StrContains(t, body, `This backup is from a different account`)
	must.StrNotContains(t, body, "You must be logged in")
}

func TestImport_Post_NoSession(t *testing.T) {
	t.Parallel()

	_, routes, _, _ := newImportHarness(t) //nolint:dogsled

	request := requestPost(t, "/tools/import", nil, nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func newImportHarness(t *testing.T) (database.Store, *mux.Router, *mocks.Sessions, mocks.TestCypher) {
	t.Helper()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	scache := mocks.NewSessions()

	handler := &importHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("import.html"),
	}

	routes := mux.NewRouter()
	routes.Handle("/tools/import", session(handler, scache))

	return store, routes, scache, cypher
}

// multipartPost builds a multipart/form-data POST carrying the given TOML
// content in a file field, plus any extra form values (e.g. the overwrite
// toggle).
func multipartPost(t *testing.T, path string, session, cypher *http.Cookie, content string, extra url.Values) *http.Request {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	part, err := writer.CreateFormFile("file", "onlylogins-backup.toml")
	must.NoError(t, err)
	_, err = part.Write([]byte(content))
	must.NoError(t, err)

	for key, values := range extra {
		for _, value := range values {
			must.NoError(t, writer.WriteField(key, value))
		}
	}

	must.NoError(t, writer.Close())

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, path, &buf)
	must.NoError(t, err)
	request.Header.Set("Content-Type", writer.FormDataContentType())

	if session != nil {
		request.AddCookie(session)
	}
	if cypher != nil {
		request.AddCookie(cypher)
	}
	return request
}

func TestImport_Post_HappyPath(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newImportHarness(t)

	payload, err := toml.Marshal(&sitecontent.ExportEverything{
		Username: "_nobody",
		Folders: []*sitecontent.ExportFolder{
			{
				Name: "work",
				Documents: []*sitecontent.ExportDocument{
					{
						Name:      "github",
						Weblinks:  []string{"https://github.com"},
						Usernames: []string{"shoenig"},
						Passwords: []string{"s3cret!"},
						Keyvals:   [][2]string{{"recovery", "backup-code"}},
						Note:      "remember the milk",
					},
				},
			},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), string(payload), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Import complete")
	must.StrContains(t, body, `class="panel summary success"`)
	must.StrContains(t, body, "1</strong> folders created")
	must.StrContains(t, body, "1</strong> documents created")
	must.StrContains(t, body, "5</strong> values added")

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
	must.Eq(t, "backup-code", document.Keyvals[0].Unlock(cypher.Cypher()))

	must.NotNil(t, document.Note)
	must.Eq(t, "remember the milk", document.Note.Unlock(cypher.Cypher()))
}

func TestImport_Post_PartialFailure(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newImportHarness(t)

	// a folder name with a space violates the folder label rules, so the import
	// records an error and the summary surfaces as a failure card
	payload, err := toml.Marshal(&sitecontent.ExportEverything{
		Username: "_nobody",
		Folders: []*sitecontent.ExportFolder{
			{Name: "bad folder"},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), string(payload), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Import complete")
	must.StrContains(t, body, `class="panel summary failure"`)
	must.StrContains(t, body, "Some items could not be imported.")
}

func TestImport_Post_OverwriteOff(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newImportHarness(t)

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	// seed an existing document in the default folder with a conflicting value
	_, err := store.Documents().Create(ctx, &sitecontent.CreateDocumentRequest{
		User:   mocks.Nobody,
		Folder: "miscellaneous",
		Label:  "github",
		Slug:   "github",
	})
	must.NoError(t, err)

	oldCiphertext, err := cypher.Cypher().Encrypt(conceal.New("https://old.example.com"))
	must.NoError(t, err)
	_, err = store.Documents().CreateWeblink(ctx, &sitecontent.CreateWeblinkRequest{
		User:      mocks.Nobody,
		Folder:    "miscellaneous",
		Document:  "github",
		URL:       "https://old.example.com",
		Encrypted: oldCiphertext,
	})
	must.NoError(t, err)

	payload, err := toml.Marshal(&sitecontent.ExportEverything{
		Username: "_nobody",
		Folders: []*sitecontent.ExportFolder{
			{
				Name: "miscellaneous",
				Documents: []*sitecontent.ExportDocument{
					{
						Name:     "github",
						Weblinks: []string{"https://new.example.com"},
					},
				},
			},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), string(payload), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "1</strong> documents skipped")

	document, err := store.Documents().Get(ctx, &sitecontent.GetDocumentRequest{
		User:     mocks.Nobody,
		Folder:   "miscellaneous",
		Document: "github",
	})
	must.NoError(t, err)
	must.SliceLen(t, 1, document.Weblinks)
	must.Eq(t, "https://old.example.com", document.Weblinks[0].Unlock(cypher.Cypher()))
}

func TestImport_Post_OverwriteOn(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newImportHarness(t)

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	_, err := store.Documents().Create(ctx, &sitecontent.CreateDocumentRequest{
		User:   mocks.Nobody,
		Folder: "miscellaneous",
		Label:  "github",
		Slug:   "github",
	})
	must.NoError(t, err)

	oldCiphertext, err := cypher.Cypher().Encrypt(conceal.New("https://old.example.com"))
	must.NoError(t, err)
	_, err = store.Documents().CreateWeblink(ctx, &sitecontent.CreateWeblinkRequest{
		User:      mocks.Nobody,
		Folder:    "miscellaneous",
		Document:  "github",
		URL:       "https://old.example.com",
		Encrypted: oldCiphertext,
	})
	must.NoError(t, err)

	payload, err := toml.Marshal(&sitecontent.ExportEverything{
		Username: "_nobody",
		Folders: []*sitecontent.ExportFolder{
			{
				Name: "miscellaneous",
				Documents: []*sitecontent.ExportDocument{
					{
						Name:     "github",
						Weblinks: []string{"https://new.example.com"},
					},
				},
			},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), string(payload), url.Values{
		"overwrite": {"true"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "1</strong> documents overwritten")

	document, err := store.Documents().Get(ctx, &sitecontent.GetDocumentRequest{
		User:     mocks.Nobody,
		Folder:   "miscellaneous",
		Document: "github",
	})
	must.NoError(t, err)
	must.SliceLen(t, 1, document.Weblinks)
	must.Eq(t, "https://new.example.com", document.Weblinks[0].Unlock(cypher.Cypher()))
}

func TestImport_Post_UsernameMismatch(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newImportHarness(t)

	payload, err := toml.Marshal(&sitecontent.ExportEverything{
		Username: "someone-else",
		Folders:  []*sitecontent.ExportFolder{},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), string(payload), nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "this backup belongs to a different account")
	must.StrNotContains(t, w.Body.String(), "Import complete")
}

func TestImport_Post_DifferentAccount(t *testing.T) {
	t.Parallel()

	store, routes, scache, cypher := newImportHarness(t)

	// a backup owned by a different account is imported only when the
	// different-account toggle is set
	payload, err := toml.Marshal(&sitecontent.ExportEverything{
		Username: "someone-else",
		Folders: []*sitecontent.ExportFolder{
			{
				Name: "work",
				Documents: []*sitecontent.ExportDocument{
					{
						Name:     "github",
						Weblinks: []string{"https://github.com"},
					},
				},
			},
		},
	})
	must.NoError(t, err)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), string(payload), url.Values{
		"different-account": {"true"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Import complete")
	must.StrContains(t, body, "1</strong> folders created")
	must.StrContains(t, body, "1</strong> documents created")

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	document, err := store.Documents().Get(ctx, &sitecontent.GetDocumentRequest{
		User:     mocks.Nobody,
		Folder:   "work",
		Document: "github",
	})
	must.NoError(t, err)
	must.SliceLen(t, 1, document.Weblinks)
	must.Eq(t, "https://github.com", document.Weblinks[0].Unlock(cypher.Cypher()))
}

func TestImport_Post_Malformed(t *testing.T) {
	t.Parallel()

	_, routes, scache, cypher := newImportHarness(t)

	sessionCookie := scache.Create(mocks.Nobody, 1*time.Minute)
	request := multipartPost(t, "/tools/import", sessionCookie, cypher.Cookie(), "not [[ valid toml {{{", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "unable to read backup file")
}
