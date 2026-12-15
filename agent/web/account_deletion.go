// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"database/sql"
	"errors"
	"fmt"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/users"
)

// canDeleteAccount reports whether the given user is allowed to delete their
// account.
//
// A user on a paid plan is still subscribed; they must cancel the
// subscription first. As a safeguard, a subscription which is still able to
// bill the customer also blocks the deletion, even if the local plan has
// already been downgraded.
func canDeleteAccount(ctx scope.C, store database.Store, uid users.Identity) (bool, error) {
	usage, uerr := store.Plans().Usage(ctx, uid)
	if uerr != nil {
		return false, fmt.Errorf("unable to get plan usage: %w", uerr)
	}

	if usage.Plan.ID == records.PlansPatreon {
		return false, nil
	}

	sub, serr := store.Stripe().GetSubscription(ctx, uid)
	if serr != nil {
		if errors.Is(serr, sql.ErrNoRows) {
			return true, nil
		}
		return false, fmt.Errorf("unable to look up subscription: %w", serr)
	}

	if subscriptionBlocksDeletion(sub.Status) {
		return false, nil
	}

	return true, nil
}

// subscriptionBlocksDeletion reports whether a subscription in the given
// status prevents the deletion of an account.
//
// Only terminal statuses, which cannot bill the customer any further, allow
// the deletion of an account.
func subscriptionBlocksDeletion(status string) bool {
	switch status {
	case "canceled", "unpaid", "incomplete_expired":
		return false
	default:
		return true
	}
}
