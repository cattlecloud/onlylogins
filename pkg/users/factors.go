// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package users

import (
	"time"

	"cattlecloud.net/onlylogins/database/records"
	"github.com/shoenig/go-conceal"
)

// Factor is the display metadata for a single enrolled second factor.
// The shared TOTP secret is deliberately absent; callers that need it (for
// verification) use FactorSecret.
type Factor struct {
	ID       records.FactorsAuto
	Label    string
	LastUsed time.Time
}

// FactorSecret pairs a factor identifier with its decrypted TOTP secret,
// used to verify a supplied code at login.
type FactorSecret struct {
	ID     records.FactorsAuto
	Secret *conceal.Text
}
