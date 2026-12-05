// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package format

import (
	"strings"

	"github.com/mileusna/useragent"
)

// UserAgent parses a raw user agent string into a compact, human-readable
// description of the client, including the browser, operating system, device,
// and device class (desktop, phone, tablet, or bot).
func UserAgent(s string) string {
	if s == "" {
		return "unknown"
	}

	ua := useragent.Parse(s)

	if ua.Bot {
		if ua.Name != "" {
			return ua.Name + " (bot)"
		}
		return "bot"
	}

	parts := make([]string, 0, 4)

	name := ua.Name
	if name == "" {
		name = "unknown"
	}
	if ua.Version != "" {
		name += " " + ua.Version
	}
	parts = append(parts, name)

	if ua.OS != "" {
		os := ua.OS
		if ua.OSVersion != "" {
			os += " " + ua.OSVersion
		}
		parts = append(parts, "on "+os)
	}

	if ua.Device != "" {
		parts = append(parts, ua.Device)
	}

	switch {
	case ua.Tablet:
		parts = append(parts, "(tablet)")
	case ua.Mobile:
		parts = append(parts, "(phone)")
	case ua.Desktop:
		parts = append(parts, "(desktop)")
	}

	return strings.Join(parts, " ")
}

// DeviceFingerprint reduces a raw user agent string into a coarse, stable
// device identity plus a human-readable description.
//
// The canonical identity deliberately excludes browser and operating system
// versions (and the device model) so that routine software updates do not
// appear as a new device. The description keeps those details for display in
// notifications.
//
// The canonical string has the form "browser|os|class", where class is one of
// desktop, phone, tablet, bot, or unknown.
func DeviceFingerprint(s string) (string, string) {
	if s == "" {
		return "unknown", "unknown"
	}

	ua := useragent.Parse(s)

	name := strings.ToLower(strings.TrimSpace(ua.Name))
	if name == "" {
		name = "unknown"
	}

	os := strings.ToLower(strings.TrimSpace(ua.OS))
	if os == "" {
		os = "unknown"
	}

	class := "unknown"
	switch {
	case ua.Bot:
		class = "bot"
	case ua.Tablet:
		class = "tablet"
	case ua.Mobile:
		class = "phone"
	case ua.Desktop:
		class = "desktop"
	}

	return UserAgent(s), name + "|" + os + "|" + class
}
