// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package payments

import (
	"errors"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/onlylogins/database/records"
	"github.com/stripe/stripe-go/v87"
)

// Null returns a Client implementation that does NOT interact with Stripe.
func Null() Client {
	return new(null)
}

type null struct {
	// nothing
}

func (n *null) PatreonProductID() string {
	return ""
}

func (n *null) PlanFromPriceID(string) (records.PlansEnum, bool) {
	return 0, false
}

func (n *null) GetOrCreateCustomer(scope.C, string, string) (string, error) {
	return "", errors.New("stripe is disabled")
}

func (n *null) CreateCheckoutSession(scope.C, string, string, string, string, string) (*stripe.CheckoutSession, error) {
	return nil, errors.New("stripe is disabled")
}

func (n *null) ConstructWebhookEvent([]byte, string) (stripe.Event, error) {
	return stripe.Event{}, errors.New("stripe is disabled")
}

func (n *null) FetchSubscription(scope.C, string) (*stripe.Subscription, error) {
	return nil, errors.New("stripe is disabled")
}

func (n *null) CreateBillingPortalSession(scope.C, string, string) (*stripe.BillingPortalSession, error) {
	return nil, errors.New("stripe is disabled")
}
