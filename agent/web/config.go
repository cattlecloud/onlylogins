// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
)

type Config struct {
	Address   string `toml:"address"`
	Port      int    `toml:"port"`
	Socket    string `toml:"socket"`
	Advertise string `toml:"advertise"`
}

func (c *Config) Validate() error {
	if c == nil {
		return errors.New("web config not set")
	}

	// a unix socket is an alternative to listening on tcp address+port
	if c.Socket != "" {
		switch {
		case c.Address != "":
			return errors.New("web config http socket cannot be combined with address")
		case c.Port != 0:
			return errors.New("web config http socket cannot be combined with port")
		case c.Advertise == "":
			return errors.New("web config http advertise must be set")
		default:
			return nil
		}
	}

	switch {
	case c.Address == "":
		return errors.New("web config http address must be set")
	case c.Port <= 1024:
		return errors.New("web config http port must be > 1024")
	case c.Advertise == "":
		return errors.New("web config http advertise must be set")
	default:
		return nil
	}
}
