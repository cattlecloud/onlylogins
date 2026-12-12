// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/codes"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/VictoriaMetrics/metrics"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

// createVault inserts a single vault owned by the sentinel "nobody" user and
// returns its unique id.
func createVault(t *testing.T, store database.Store, cypher mocks.TestCypher) records.VaultsUnique {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	vk := encrypt.Key()
	wrapped, err := encrypt.Wrap(vk, cypher.Cypher())
	must.NoError(t, err)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, store.Vaults().Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      mocks.Nobody,
		WrappedKey: wrapped,
	}))

	return uid
}

func newVaultHandler(t *testing.T, store database.Store, cypher encrypt.Cypher) *vaultHTTP {
	t.Helper()

	return &vaultHTTP{
		log:         ulog.New("test"),
		store:       store,
		cypher:      cypher,
		emails:      emails.New(metrics.NewSet(), emails.Null()),
		composer:    &messages.Composer{From: "no-reply@onlylogins.net", BaseURL: "https://onlylogins.net"},
		environment: env,
		html:        ui.Load("vault.html"),
	}
}

func TestVault_Get_Owner(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := newVaultHandler(t, store, cypher.Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodGet, http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestGet(t, "/vaults/"+string(uid), cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()

	// the owner sees the vault title and the members list
	must.StrContains(t, body, "<h1>Family</h1>")
	must.StrContains(t, body, "_nobody")
	must.StrContains(t, body, ">owner<")

	// the owner sees the Danger Zone with the delete action
	must.StrContains(t, body, "Danger Zone")
	must.StrContains(t, body, `class="danger-zone"`)
	must.StrContains(t, body, `hx-delete="/vaults/`+string(uid)+`"`)
	must.StrContains(t, body, "Delete vault")
}

func TestVault_Delete_HappyPath(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := newVaultHandler(t, store, cypher.Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodGet, http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/vaults/"+string(uid), cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults", w.Header().Get("HX-Redirect"))

	count, err := store.Vaults().Count(t.Context())
	must.NoError(t, err)
	must.Zero(t, count)
}

func TestVault_Delete_NoSession(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	handler := newVaultHandler(t, store, mocks.NewTestCypher().Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodGet, http.MethodDelete)

	// no cookie -> forced to login
	request := requestDelete(t, "/vaults/ABCD-EFGH-IJKL-MNOP", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/login", w.Header().Get("HX-Redirect"))
}

func TestVault_Delete_NonOwner(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := newVaultHandler(t, store, cypher.Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodGet, http.MethodDelete)

	// a different user who is not an owner of the vault
	cookie := ss.Sessions.Create(users.Identity(2), 1*time.Minute)

	request := requestDelete(t, "/vaults/"+string(uid), cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	// the delete is refused; the SQL owner check means 0 rows are deleted
	must.Eq(t, http.StatusInternalServerError, w.Code)

	count, err := store.Vaults().Count(t.Context())
	must.NoError(t, err)
	must.One(t, count)
}
