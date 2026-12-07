// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http/httptest"
	"testing"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/payments"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func TestModPlans_ServeHTTP(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)

	routes := mux.NewRouter()
	routes.Handle("/moderate/plans", &modPlansHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Mod("mod_plans.html"),
	})

	request := requestGet(t, "/moderate/plans", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `<div class="modpage plans">`)
	must.StrContains(t, body, `stripe customers`)
	must.StrContains(t, body, `scheduled cancellations`)
	must.StrContains(t, body, `subscription status`)
	must.StrNotContains(t, body, `stripe webhook events need attention`)
}

func TestModPlans_StripeProblem(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	created, err := store.Stripe().RecordEvent(ctx, &payments.StripeEvent{
		ID:      "evt_test_plans_problem",
		Type:    "invoice.paid",
		Payload: []byte(`{}`),
	})
	must.NoError(t, err)
	must.True(t, created)

	must.NoError(t, store.Stripe().MarkEventDead(ctx, "evt_test_plans_problem", "invalid event payload"))

	routes := mux.NewRouter()
	routes.Handle("/moderate/plans", &modPlansHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Mod("mod_plans.html"),
	})

	request := requestGet(t, "/moderate/plans", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	body := w.Body.String()
	must.StrContains(t, body, `stripe webhook events need attention`)
	must.StrContains(t, body, `evt_test_plans_problem`)
	must.StrContains(t, body, `invalid event payload`)
}
