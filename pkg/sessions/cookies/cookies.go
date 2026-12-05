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

	// Device is the name of the HTTP cookie responsible for identifying a
	// user's device across logins, used to detect never-before-seen devices.
	Device = "onlylogins-device"
)
