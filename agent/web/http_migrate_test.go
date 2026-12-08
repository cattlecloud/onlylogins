// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http/httptest"
	"testing"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func TestMigrate_ServeHTTP(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate", &migrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate.html"),
	})

	request := requestGet(t, "/tools/migrate", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle tools">`)
	must.StrContains(t, body, "Migrate your data")
}

func TestMigrate_ServeHTTP_ListsBitwarden(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate", &migrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate.html"),
	})

	request := requestGet(t, "/tools/migrate", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `href="/tools/migrate/bitwarden"`)
	must.StrContains(t, body, "Migrate from Bitwarden")
	must.StrContains(t, body, "Bitwarden")
}

func TestMigrate_ServeHTTP_ListsLastPass(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate", &migrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate.html"),
	})

	request := requestGet(t, "/tools/migrate", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `href="/tools/migrate/lastpass"`)
	must.StrContains(t, body, "Migrate from LastPass")
	must.StrContains(t, body, "LastPass")
}

func TestMigrate_ServeHTTP_Lists1Password(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/tools/migrate", &migrateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		html:        ui.Load("migrate.html"),
	})

	request := requestGet(t, "/tools/migrate", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `href="/tools/migrate/1password"`)
	must.StrContains(t, body, "Migrate from 1Password")
	must.StrContains(t, body, "1Password")
}
