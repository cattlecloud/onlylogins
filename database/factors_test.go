// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/pkg/totp"
	"github.com/shoenig/test/must"
)

func TestFactors_AddListSecretsRemove(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t)

	// argon burns time minting users; allow for it
	ctx, cancel := scope.WithTTL(t.Context(), 1*time.Minute)
	t.Cleanup(cancel)

	cypher := mocks.NewTestCypher().Cypher()
	factors := db.Factors(cypher)

	alice := insertUser(t, ctx, db, "alice")
	bob := insertUser(t, ctx, db, "bob")

	t.Run("starts empty", func(t *testing.T) {
		list, err := factors.List(ctx, alice)
		must.NoError(t, err)
		must.Len(t, 0, list)
	})

	t.Run("enroll multiple factors", func(t *testing.T) {
		secret := totp.Secret()
		must.NoError(t, factors.Add(ctx, alice, "my phone", secret))

		secret2 := totp.Secret()
		must.NoError(t, factors.Add(ctx, alice, "my tablet", secret2))

		list, err := factors.List(ctx, alice)
		must.NoError(t, err)
		must.Len(t, 2, list)
		must.Eq(t, "my phone", list[0].Label)
		must.Eq(t, "my tablet", list[1].Label)
		must.True(t, list[0].LastUsed.IsZero())
	})

	t.Run("secrets round trip decrypted", func(t *testing.T) {
		secret := totp.Secret()
		must.NoError(t, factors.Add(ctx, alice, "work laptop", secret))

		secrets, err := factors.Secrets(ctx, alice)
		must.NoError(t, err)
		must.Len(t, 3, secrets)

		var found bool
		for _, s := range secrets {
			if s.Secret.Equal(secret) {
				found = true
			}
		}
		must.True(t, found)
	})

	t.Run("touch updates last used", func(t *testing.T) {
		list, err := factors.List(ctx, alice)
		must.NoError(t, err)
		must.Positive(t, len(list))

		factorID := list[0].ID
		must.NoError(t, factors.Touch(ctx, alice, factorID))

		list, err = factors.List(ctx, alice)
		must.NoError(t, err)
		must.False(t, list[0].LastUsed.IsZero())
	})

	t.Run("remove deletes only owned factor", func(t *testing.T) {
		list, err := factors.List(ctx, alice)
		must.NoError(t, err)
		must.Positive(t, len(list))

		before := len(list)
		must.NoError(t, factors.Remove(ctx, alice, list[0].ID))

		after, err := factors.List(ctx, alice)
		must.NoError(t, err)
		must.Eq(t, before-1, len(after))
	})

	t.Run("cannot remove another users factor", func(t *testing.T) {
		secret := totp.Secret()
		must.NoError(t, factors.Add(ctx, bob, "bob phone", secret))

		bobList, err := factors.List(ctx, bob)
		must.NoError(t, err)
		must.Len(t, 1, bobList)

		must.Error(t, factors.Remove(ctx, alice, bobList[0].ID))
	})

	t.Run("cannot touch another users factor", func(t *testing.T) {
		bobList, err := factors.List(ctx, bob)
		must.NoError(t, err)
		must.Len(t, 1, bobList)

		must.Error(t, factors.Touch(ctx, alice, bobList[0].ID))
	})
}
