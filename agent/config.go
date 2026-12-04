// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package agent

import (
	"errors"
	"fmt"

	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/web"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/crons"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/memcache"
	"cattlecloud.net/onlylogins/pkg/payments"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/BurntSushi/toml"
)

func ConfigFrom(filepath string) (*Config, error) {
	cfg := new(Config)

	if _, err := toml.DecodeFile(filepath, cfg); err != nil {
		return nil, fmt.Errorf("unable to load config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

type Config struct {
	Runtime  *runtime.Config  `toml:"runtime"`
	Users    *users.Config    `toml:"users"`
	HTTP     *web.Config      `toml:"http"`
	Database *database.Config `toml:"database"`
	Cache    *memcache.Config `toml:"memcache"`
	SMTP     *emails.Config   `toml:"smtp"`
	Cypher   *encrypt.Config  `toml:"vault"`
	Crons    *crons.Configs   `toml:"crons"`
	Stripe   *payments.Config `toml:"stripe"`
}

func (c *Config) Validate() error {
	if c == nil {
		return errors.New("agent config is not set")
	}
	if err := c.Runtime.Validate(); err != nil {
		return err
	}
	if err := c.Users.Validate(); err != nil {
		return err
	}
	if err := c.Database.Validate(); err != nil {
		return err
	}
	if err := c.HTTP.Validate(); err != nil {
		return err
	}
	if err := c.SMTP.Validate(); err != nil {
		return err
	}
	if err := c.Cache.Validate(); err != nil {
		return err
	}
	if err := c.Cypher.Validate(); err != nil {
		return err
	}
	if err := c.Crons.Validate(); err != nil {
		return err
	}
	if err := c.Stripe.Validate(); err != nil {
		return err
	}
	return c.validateEnvironment()
}

// validateEnvironment ensures a non-local deployment is secure
//
// - sources cypher passphrase from a TPM sealed blob
func (c *Config) validateEnvironment() error {
	if !runtime.Setup(c.Runtime).NonLocal() {
		return nil
	}
	if c.Cypher.Passphrase != "" {
		return errors.New("vault passphrase must not be set in staging or production")
	}
	if c.Cypher.Sealed == "" {
		return errors.New("vault sealed must be set in staging or production")
	}
	return nil
}
