// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"github.com/gorilla/mux"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

func newVaultItemsRouter(t *testing.T, store database.Store) (*mux.Router, *mocks.Sessions) {
	t.Helper()

	scache := mocks.NewSessions()
	router := mux.NewRouter()

	router.Handle((&vaultWeblinkHTMX{}).Path(), &vaultWeblinkHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultWeblinkEntryHTMX{}).Path(), &vaultWeblinkEntryHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultUsernameHTMX{}).Path(), &vaultUsernameHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultUsernameEntryHTMX{}).Path(), &vaultUsernameEntryHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultKeyvalHTMX{}).Path(), &vaultKeyvalHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultKeyvalEntryHTMX{}).Path(), &vaultKeyvalEntryHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultNoteHTMX{}).Path(), &vaultNoteHTMX{log: ulog.New("test"), store: store})
	router.Handle((&vaultNoteEntryHTMX{}).Path(), &vaultNoteEntryHTMX{log: ulog.New("test"), store: store})

	return router, scache
}

func vaultKeyCypher(t *testing.T, store database.Store, vault records.VaultsUnique, cypher mocks.TestCypher) encrypt.Cypher {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	v, err := store.Vaults().Get(ctx, mocks.Nobody, vault)
	must.NoError(t, err)
	vk, err := encrypt.Unwrap(v.WrappedKey, cypher.Cypher())
	must.NoError(t, err)
	return encrypt.New(vk)
}

func TestVaultWeblink_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	router, scache := newVaultItemsRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/weblink/create/"+string(uid)+"/bank", cookie, url.Values{
		"url": {"https://example.com"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/bank", w.Header().Get("HX-Redirect"))

	doc, err := store.Vaults().GetDocument(t.Context(), &sitecontent.GetVaultDocumentRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank",
	})
	must.NoError(t, err)
	must.Len(t, 1, doc.Weblinks)
	must.Eq(t, "https://example.com", doc.Weblinks[0].Unlock(vaultKeyCypher(t, store, uid, cypher)))
}

func TestVaultUsername_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	router, scache := newVaultItemsRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/username/create/"+string(uid)+"/bank", cookie, url.Values{
		"username": {"alice"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/bank", w.Header().Get("HX-Redirect"))

	doc, err := store.Vaults().GetDocument(t.Context(), &sitecontent.GetVaultDocumentRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank",
	})
	must.NoError(t, err)
	must.Len(t, 1, doc.Usernames)
	must.Eq(t, "alice", doc.Usernames[0].Unlock(vaultKeyCypher(t, store, uid, cypher)))
}

func TestVaultKeyval_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	router, scache := newVaultItemsRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/keyval/create/"+string(uid)+"/bank", cookie, url.Values{
		"key":   {"api-key"},
		"value": {"secret-value"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/bank", w.Header().Get("HX-Redirect"))

	doc, err := store.Vaults().GetDocument(t.Context(), &sitecontent.GetVaultDocumentRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank",
	})
	must.NoError(t, err)
	must.Len(t, 1, doc.Keyvals)
	must.Eq(t, "api-key", doc.Keyvals[0].K.Unveil())
	must.Eq(t, "secret-value", doc.Keyvals[0].Unlock(vaultKeyCypher(t, store, uid, cypher)))
}

func TestVaultNote_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	router, scache := newVaultItemsRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/note/create/"+string(uid)+"/bank", cookie, url.Values{
		"note": {"remember the milk"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/bank", w.Header().Get("HX-Redirect"))

	doc, err := store.Vaults().GetDocument(t.Context(), &sitecontent.GetVaultDocumentRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank",
	})
	must.NoError(t, err)
	must.NotNil(t, doc.Note)
	must.Eq(t, "remember the milk", doc.Note.Unlock(vaultKeyCypher(t, store, uid, cypher)))
}

func TestVaultWeblink_Delete(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	ciphertext, err := vaultKeyCypher(t, store, uid, cypher).Encrypt(conceal.New("https://example.com"))
	must.NoError(t, err)
	id, err := store.Vaults().CreateWeblink(ctx, &sitecontent.CreateVaultWeblinkRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank", URL: "https://example.com", Encrypted: ciphertext,
	})
	must.NoError(t, err)

	router, scache := newVaultItemsRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/internal/vault/weblink/delete/"+string(uid)+"/bank/"+strconv.Itoa(int(id)), cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)
	must.Eq(t, http.StatusOK, w.Code)

	doc, err := store.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank",
	})
	must.NoError(t, err)
	must.Len(t, 0, doc.Weblinks)
}

func TestVaultNote_Delete(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	ciphertext, err := vaultKeyCypher(t, store, uid, cypher).Encrypt(conceal.New("remember the milk"))
	must.NoError(t, err)
	id, err := store.Vaults().CreateNote(ctx, &sitecontent.CreateVaultNoteRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank", Encrypted: ciphertext,
	})
	must.NoError(t, err)

	router, scache := newVaultItemsRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/internal/vault/note/delete/"+string(uid)+"/bank/"+strconv.Itoa(int(id)), cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)
	must.Eq(t, http.StatusOK, w.Code)

	doc, err := store.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User: mocks.Nobody, Vault: uid, Document: "bank",
	})
	must.NoError(t, err)
	must.Nil(t, doc.Note)
}
