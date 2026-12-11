// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func createVaultDocument(t *testing.T, store database.Store, vault records.VaultsUnique, label, slug string) {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	_, err := store.Vaults().CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  mocks.Nobody,
		Vault: vault,
		Label: label,
		Slug:  slug,
	})
	must.NoError(t, err)
}

func TestVaultDocuments_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := &vaultDocumentsHTTP{
		log:   ulog.New("test"),
		store: store,
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/documents", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid)+"/documents", cookie, url.Values{
		"label": {"Bank"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/bank", w.Header().Get("HX-Redirect"))

	docs, err := store.Vaults().ListDocuments(t.Context(), &sitecontent.ListVaultDocumentsRequest{
		User:  mocks.Nobody,
		Vault: uid,
	})
	must.NoError(t, err)
	must.Len(t, 1, docs)
	must.Eq(t, "Bank", docs[0].Label)
	must.Eq(t, "bank", docs[0].Slug)
}

func TestVaultDocument_Get(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	handler := &vaultDocumentHTTP{
		log:         ulog.New("test"),
		store:       store,
		environment: env,
		html:        ui.Load("vault_document.html"),
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/documents/{document}", ss).Methods(http.MethodGet, http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/vaults/"+string(uid)+"/documents/bank", cookie)
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "<h1>Bank</h1>")
	must.StrContains(t, body, "Add the password login for this account.")
	must.StrContains(t, body, `hx-delete="/vaults/`+string(uid)+`/documents/bank"`)
	must.StrContains(t, body, "Delete document")
}

func TestVaultDocument_Delete(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	handler := &vaultDocumentHTTP{
		log:         ulog.New("test"),
		store:       store,
		environment: env,
		html:        ui.Load("vault_document.html"),
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/documents/{document}", ss).Methods(http.MethodGet, http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/vaults/"+string(uid)+"/documents/bank", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid), w.Header().Get("HX-Redirect"))

	docs, err := store.Vaults().ListDocuments(t.Context(), &sitecontent.ListVaultDocumentsRequest{
		User:  mocks.Nobody,
		Vault: uid,
	})
	must.NoError(t, err)
	must.Len(t, 0, docs)
}

func TestVaultDocuments_Create_AtDocumentLimit(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	// fill the free-plan document limit with vault documents
	for i := range 256 {
		_, err := store.Vaults().CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
			User:  mocks.Nobody,
			Vault: uid,
			Label: fmt.Sprintf("doc-%03d", i),
			Slug:  fmt.Sprintf("doc-%03d", i),
		})
		must.NoError(t, err)
	}

	handler := &vaultDocumentsHTTP{
		log:   ulog.New("test"),
		store: store,
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/documents", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid)+"/documents", cookie, url.Values{
		"label": {"overflow"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	// the quota violation surfaces as a friendly inline error, not a 500
	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="error" hx-swap-oob="true">`)
	must.StrContains(t, w.Body.String(), "you have reached your plan&#39;s document limit")
}

func TestVaultDocument_Rename(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	handler := &renameVaultDocumentHTMX{
		log:   ulog.New("test"),
		store: store,
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/internal/vault/document/rename/{vault}/{document}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/document/rename/"+string(uid)+"/bank", cookie, url.Values{
		"label": {"Banking"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/banking", w.Header().Get("HX-Redirect"))

	doc, err := store.Vaults().GetDocument(t.Context(), &sitecontent.GetVaultDocumentRequest{
		User:     mocks.Nobody,
		Vault:    uid,
		Document: "banking",
	})
	must.NoError(t, err)
	must.Eq(t, "Banking", doc.Label)
}
