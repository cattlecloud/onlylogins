// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package cookies

const (
	// Session is the name of the HTTP cookie responsible for the user's
	// session information.
	Session = "onlylogins-session"

	// Encryption is the name of the HTTP cooke responsible for the
	// user's secret encryption key.
	Encryption = "onlylogins-encryption"

	// Fingerprint is the name of the HTTP cookie responsible for identifying
	// know devices so we can detect unusual activity.
	Fingerprint = "onlylogins-fingerprint"

	// Pending is the name of the HTTP cookie responsible for carrying the
	// short-lived token that bridges the gap between the passphrase step and
	// the second-factor step of a login.
	Pending = "onlylogins-pending"

	// Enroll is the name of the HTTP cookie responsible for carrying the
	// short-lived token that bridges the gap between generating and confirming
	// a newly enrolled second factor.
	Enroll = "onlylogins-enroll"
)
