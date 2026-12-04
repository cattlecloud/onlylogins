// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package emails

import "errors"

type Config struct {
	Outbound string `toml:"outbound"`
	Port     int    `toml:"port"`
	Username string `toml:"username"`
	Password string `toml:"password"`
	From     string `toml:"from"`
	ReplyTo  string `toml:"reply-to"`
}

// Empty reports whether the SMTP configuration is absent (disabled).
func (c *Config) Empty() bool {
	return c == nil
}

func (c *Config) Validate() error {
	if c.Empty() {
		return nil
	}

	if c.Outbound == "" {
		return errors.New("smtp outbound server must be set")
	}

	if c.Port <= 0 {
		return errors.New("smtp outbound port must be set")
	}

	if c.From == "" {
		return errors.New("smtp from address must be set")
	}

	// auth is optional, but must be set all-or-nothing
	if (c.Username == "") != (c.Password == "") {
		return errors.New("smtp username and password must both be set")
	}

	return nil
}
