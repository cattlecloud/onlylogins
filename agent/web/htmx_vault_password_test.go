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
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"github.com/gorilla/mux"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

func newVaultPasswordRouter(t *testing.T, store database.Store) (*mux.Router, *mocks.Sessions) {
	t.Helper()

	scache := mocks.NewSessions()
	router := mux.NewRouter()

	router.Handle((&vaultPasswordHTMX{}).Path(), &vaultPasswordHTMX{
		log:   ulog.New("test"),
		store: store,
	})

	router.Handle((&vaultPasswordEntryHTMX{}).Path(), &vaultPasswordEntryHTMX{
		log:   ulog.New("test"),
		store: store,
	})

	return router, scache
}

func TestVaultPassword_Create(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	router, scache := newVaultPasswordRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/password/create/"+string(uid)+"/bank", cookie, url.Values{
		"password": {"hunter2hunter2hunter2"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid)+"/documents/bank", w.Header().Get("HX-Redirect"))

	// the password is stored encrypted under the vault key
	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	vault, verr := store.Vaults().Get(ctx, mocks.Nobody, uid)
	must.NoError(t, verr)
	vk, uerr := encrypt.Unwrap(vault.WrappedKey, cypher.Cypher())
	must.NoError(t, uerr)
	vaultKey := encrypt.New(vk)

	doc, derr := store.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User:     mocks.Nobody,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, derr)
	must.Len(t, 1, doc.Passwords)
	must.Eq(t, "hunter2hunter2hunter2", doc.Passwords[0].Unlock(vaultKey))
}

func TestVaultPassword_Delete(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)
	createVaultDocument(t, store, uid, "Bank", "bank")

	// seed one password encrypted under the vault key
	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	vault, verr := store.Vaults().Get(ctx, mocks.Nobody, uid)
	must.NoError(t, verr)
	vk, uerr := encrypt.Unwrap(vault.WrappedKey, cypher.Cypher())
	must.NoError(t, uerr)
	vaultKey := encrypt.New(vk)

	ciphertext, cerr := vaultKey.Encrypt(conceal.New("s3cret!"))
	must.NoError(t, cerr)
	id, cerr2 := store.Vaults().CreatePassword(ctx, &sitecontent.CreateVaultPasswordRequest{
		User:      mocks.Nobody,
		Vault:     uid,
		Document:  "bank",
		Encrypted: ciphertext,
	})
	must.NoError(t, cerr2)
	must.Positive(t, id)

	router, scache := newVaultPasswordRouter(t, store)
	ss := session(router, scache)
	cookie := scache.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/internal/vault/password/delete/"+string(uid)+"/bank/"+strconv.Itoa(int(id)), cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)

	doc, derr := store.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User:     mocks.Nobody,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, derr)
	must.Len(t, 0, doc.Passwords)
}
