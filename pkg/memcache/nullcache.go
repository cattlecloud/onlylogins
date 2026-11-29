// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package memcache

import (
	"time"

	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// Null returns a Client implementation that does NOT store data outside of
// the onlylogins process memory.
func Null() Client {
	return new(nullCache)
}

type nullCache struct {
	// nothing
}

func (n *nullCache) SessionPut(users.Identity, *conceal.Text, time.Duration) {
	// do nothing
}

func (n *nullCache) SessionTouch(*Item[users.Identity], *conceal.Text, time.Duration) {
	// do nothing
}

func (n *nullCache) SessionGet(*conceal.Text) (*Item[users.Identity], bool) {
	return nil, false
}

func (n *nullCache) SessionDelete(*conceal.Text) error {
	return nil
}
