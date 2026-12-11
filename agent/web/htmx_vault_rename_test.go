// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func TestVault_Rename(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := &renameVaultHTMX{
		log:   ulog.New("test"),
		store: store,
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/internal/vault/rename/{vault}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/internal/vault/rename/"+string(uid), cookie, url.Values{
		"label": {"Household"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid), w.Header().Get("HX-Redirect"))

	vault, err := store.Vaults().Get(t.Context(), mocks.Nobody, uid)
	must.NoError(t, err)
	must.Eq(t, "Household", vault.Label)
}

func TestVault_Rename_BadLabel(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := &renameVaultHTMX{
		log:   ulog.New("test"),
		store: store,
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/internal/vault/rename/{vault}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	// a label with no letters or numbers fails Validate()
	request := requestPost(t, "/internal/vault/rename/"+string(uid), cookie, url.Values{
		"label": {"!!!"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	// the error is targeted at the rename form's own error slot
	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="rename-vault-error" class="error" hx-swap-oob="true">`)
}
