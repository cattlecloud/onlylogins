// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"html/template"
	"net/http"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/payments"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
)

type modPlansContent struct {
	// Plans are the plan definitions, ordered by id.
	Plans []*sitecontent.Plan

	// Subscribers maps each plan id to its number of subscribers.
	Subscribers map[records.PlansEnum]int

	// StripeCustomers is the number of users with a stripe customer record.
	StripeCustomers int

	// SubscriptionStatuses is the count of subscriptions in each status.
	SubscriptionStatuses []*payments.SubscriptionStatusCount

	// ScheduledCancellations is the number of subscriptions scheduled to
	// cancel at period end.
	ScheduledCancellations int

	// StripeProblems are the webhook events which could not be applied, and
	// which need attention.
	StripeProblems []*payments.StripeEvent
}

type modPlansHTTP struct {
	log   *ulog.Log
	store database.Store
	html  *template.Template
}

func (h *modPlansHTTP) Path() string {
	return "/moderate/plans"
}

func (h *modPlansHTTP) Methods() []string {
	return []string{http.MethodGet}
}

func (h *modPlansHTTP) Consumer() consumer {
	return moderate
}

func (h *modPlansHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet: h.get,
		},
	)
}

func (h *modPlansHTTP) get(ctx scope.C, w http.ResponseWriter, _ *http.Request) error {
	// lookup plan definitions
	plans, lerr := h.store.Plans().List(ctx)
	if lerr != nil {
		return abort(h.log, w, lerr)
	}

	// count subscribers per plan
	subscribers, serr := h.store.Plans().SubscriberCounts(ctx)
	if serr != nil {
		return abort(h.log, w, serr)
	}

	// count stripe customers
	customers, cerr := h.store.Stripe().CountCustomers(ctx)
	if cerr != nil {
		return abort(h.log, w, cerr)
	}

	// count subscriptions per status
	statuses, xerr := h.store.Stripe().SubscriptionStatuses(ctx)
	if xerr != nil {
		return abort(h.log, w, xerr)
	}

	// count scheduled cancellations
	cancellations, caerr := h.store.Stripe().ScheduledCancellations(ctx)
	if caerr != nil {
		return abort(h.log, w, caerr)
	}

	// lookup stripe problems
	problems, perr := h.store.Stripe().ProblemEvents(
		ctx,
		time.Now().Add(-stripeProblemAge),
		stripeProblemLimit,
	)
	if perr != nil {
		return abort(h.log, w, perr)
	}

	content := &modPlansContent{
		Plans:                  plans,
		Subscribers:            subscribers,
		StripeCustomers:        customers,
		SubscriptionStatuses:   statuses,
		ScheduledCancellations: cancellations,
		StripeProblems:         problems,
	}

	if err := h.html.ExecuteTemplate(w, "layout", content); err != nil {
		h.log.E.Fmt("unable to render plans moderation page: %v", err)
	}

	return nil
}
