// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package users

import (
	"time"

	"github.com/shoenig/go-conceal"
)

const (
	// PendingLoginTTL is how long an intermediate login state may last before
	// forcing the user to restart the login flow (i.e. enter their passphrase).
	PendingLoginTTL = 7 * time.Minute

	// PendingEnrollmentTTL is how long the state between generating a TOTP
	// secret and confirming it with a valid code may last.
	PendingEnrollmentTTL = 7 * time.Minute
)

// PendingLogin is the transient state held between the passphrase and
// second-factor steps of a login.
type PendingLogin struct {
	ID       Identity
	Username string
	Key      *conceal.Bytes
}

// PendingEnrollment is the transient state held between generating a TOTP
// secret and confirming that the user can produce valid codes with it.
type PendingEnrollment struct {
	UserID Identity
	Label  string
	Secret *conceal.Text
}
