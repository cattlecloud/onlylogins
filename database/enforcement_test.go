// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"fmt"
	"testing"

	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

func TestEnforcement_quotas(t *testing.T) {
	t.Parallel()

	t.Run("within limit", func(t *testing.T) {
		db, ctx := openTestDB(t)

		// under the free plan limit of 256
		for i := range 5 {
			insertDocument(t, ctx, db, mocks.Nobody, fmt.Sprintf("doc-%02d", i))
		}

		// creating another document still succeeds
		_, err := db.Documents().Create(ctx, &sitecontent.CreateDocumentRequest{
			User:   mocks.Nobody,
			Folder: "miscellaneous",
			Label:  "another",
			Slug:   "another",
		})
		must.NoError(t, err)
	})

	t.Run("at limit", func(t *testing.T) {
		db, ctx := openTestDB(t)

		// exhaust the free-plan document limit
		for i := range 256 {
			insertDocument(t, ctx, db, mocks.Nobody, fmt.Sprintf("doc-%03d", i))
		}

		// the 257th create must be rejected by the enforcement.quotas check
		_, err := db.Documents().Create(ctx, &sitecontent.CreateDocumentRequest{
			User:   mocks.Nobody,
			Folder: "miscellaneous",
			Label:  "over-the-limit",
			Slug:   "over-the-limit",
		})
		must.ErrorIs(t, err, ErrQuotaExceeded)
	})
}

func TestEnforcement_items(t *testing.T) {
	t.Parallel()

	t.Run("within limit", func(t *testing.T) {
		db, ctx := openTestDB(t)
		cypher := mocks.NewTestCypher()

		insertDocument(t, ctx, db, mocks.Nobody, "github")

		// fill the per-type cap
		for i := range ItemLimit {
			insertWeblink(t, ctx, db, mocks.Nobody, "github", fmt.Sprintf("https://example.com/%d", i), cypher)
		}

		// the 101st weblink must be rejected
		ciphertext, cerr := cypher.Cypher().Encrypt(conceal.New("https://example.com/overflow"))
		must.NoError(t, cerr)

		_, err := db.Documents().CreateWeblink(ctx, &sitecontent.CreateWeblinkRequest{
			User:      mocks.Nobody,
			Folder:    "miscellaneous",
			Document:  "github",
			URL:       "https://example.com/overflow",
			Encrypted: ciphertext,
		})
		must.ErrorIs(t, err, ErrItemLimit)
	})

	t.Run("types are independent", func(t *testing.T) {
		db, ctx := openTestDB(t)
		cypher := mocks.NewTestCypher()

		insertDocument(t, ctx, db, mocks.Nobody, "github")

		// fill weblinks to the cap
		for i := range ItemLimit {
			insertWeblink(t, ctx, db, mocks.Nobody, "github", fmt.Sprintf("https://example.com/%d", i), cypher)
		}

		// other value types are unaffected
		insertUsername(t, ctx, db, mocks.Nobody, "github", "alice", cypher)
		insertPassword(t, ctx, db, mocks.Nobody, "github", "s3cret", cypher)

		keyCipher, kerr := cypher.Cypher().Encrypt(conceal.New("abc123"))
		must.NoError(t, kerr)
		_, err := db.Documents().CreateKeyval(ctx, &sitecontent.CreateKeyvalRequest{
			User:      mocks.Nobody,
			Folder:    "miscellaneous",
			Document:  "github",
			Key:       "api_key",
			Encrypted: keyCipher,
		})
		must.NoError(t, err)
	})
}

func TestEnforcement_quotas_on_values(t *testing.T) {
	t.Parallel()

	t.Run("blocks adding at document limit", func(t *testing.T) {
		db, ctx := openTestDB(t)
		cypher := mocks.NewTestCypher()

		// one document with one existing weblink
		insertDocument(t, ctx, db, mocks.Nobody, "github")
		wid := insertWeblink(t, ctx, db, mocks.Nobody, "github", "https://example.com", cypher)

		// fill the rest of the free-plan document limit (256 total)
		for i := range 255 {
			insertDocument(t, ctx, db, mocks.Nobody, fmt.Sprintf("doc-%03d", i))
		}

		// adding another weblink is rejected
		ciphertext, cerr := cypher.Cypher().Encrypt(conceal.New("https://other.example.com"))
		must.NoError(t, cerr)
		_, err := db.Documents().CreateWeblink(ctx, &sitecontent.CreateWeblinkRequest{
			User:      mocks.Nobody,
			Folder:    "miscellaneous",
			Document:  "github",
			URL:       "https://other.example.com",
			Encrypted: ciphertext,
		})
		must.ErrorIs(t, err, ErrQuotaExceeded)

		// the existing value is still readable, updatable, and deletable
		w, werr := db.Documents().GetWeblink(ctx, &sitecontent.GetWeblinkRequest{
			ID: wid, User: mocks.Nobody, Folder: "miscellaneous", Document: "github",
		})
		must.NoError(t, werr)
		must.Eq(t, "https://example.com", w.Unlock(cypher.Cypher()))

		updated, uerr := cypher.Cypher().Encrypt(conceal.New("https://updated.example.com"))
		must.NoError(t, uerr)
		must.NoError(t, db.Documents().UpdateWeblink(ctx, &sitecontent.UpdateWeblinkRequest{
			ID: wid, User: mocks.Nobody, Folder: "miscellaneous", Document: "github",
			URL: "https://updated.example.com", Encrypted: updated,
		}))

		must.NoError(t, db.Documents().DeleteWeblink(ctx, &sitecontent.DeleteWeblinkRequest{
			ID: wid, User: mocks.Nobody, Folder: "miscellaneous", Document: "github",
		}))
	})

	t.Run("blocks adding after downgrade", func(t *testing.T) {
		db, ctx := openTestDB(t)
		cypher := mocks.NewTestCypher()

		// upgrade so we may create more than the free-plan limit
		upgradeUser(ctx, t, db.Stripe(), mocks.Nobody, records.PlansPatreon)

		insertDocument(t, ctx, db, mocks.Nobody, "github")
		for i := range 256 {
			insertDocument(t, ctx, db, mocks.Nobody, fmt.Sprintf("doc-%03d", i))
		}

		// downgrade back to free, leaving the account over its document limit
		upgradeUser(ctx, t, db.Stripe(), mocks.Nobody, records.PlansFree)

		ciphertext, cerr := cypher.Cypher().Encrypt(conceal.New("https://example.com"))
		must.NoError(t, cerr)
		_, err := db.Documents().CreateWeblink(ctx, &sitecontent.CreateWeblinkRequest{
			User:      mocks.Nobody,
			Folder:    "miscellaneous",
			Document:  "github",
			URL:       "https://example.com",
			Encrypted: ciphertext,
		})
		must.ErrorIs(t, err, ErrQuotaExceeded)
	})
}
