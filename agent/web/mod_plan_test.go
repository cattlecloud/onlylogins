// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func newModPlanRouter(t *testing.T) *mux.Router {
	t.Helper()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/moderate/plans/{plan}", &modPlanHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Mod("mod_plan.html"),
	})
	return routes
}

func TestModPlan_Get(t *testing.T) {
	t.Parallel()

	routes := newModPlanRouter(t)

	request := requestGet(t, "/moderate/plans/1", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="modpage plan">`)
	must.StrContains(t, body, `plan - free`)
	must.StrContains(t, body, `name="docs_limit"`)
	must.StrContains(t, body, `value="256"`)
	must.StrNotContains(t, body, `plan updated`)
}

func TestModPlan_Post_Update(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/moderate/plans/{plan}", &modPlanHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Mod("mod_plan.html"),
	})

	r := postForm(t, http.MethodPost, "/moderate/plans/1", url.Values{
		"docs_limit": {"512"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/moderate/plans/1?updated=true", w.Header().Get("HX-Redirect"))

	ctx, cancel := scope.TTL(testwait)
	defer cancel()
	plan, err := store.Plans().Get(ctx, records.PlansFree)
	must.NoError(t, err)
	must.Eq(t, 512, plan.DocumentsLimit)
}

func TestModPlan_Post_Invalid(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/moderate/plans/{plan}", &modPlanHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Mod("mod_plan.html"),
	})

	r := postForm(t, http.MethodPost, "/moderate/plans/1", url.Values{
		"docs_limit": {"0"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="error" hx-swap-oob="true">`)
	must.StrContains(t, w.Body.String(), "docs limit must be between 1 and 100000")

	// the plan is unchanged
	ctx, cancel := scope.TTL(testwait)
	defer cancel()
	plan, err := store.Plans().Get(ctx, records.PlansFree)
	must.NoError(t, err)
	must.Eq(t, 256, plan.DocumentsLimit)
}
