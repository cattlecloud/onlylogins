// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"database/sql"
	"errors"

	"cattlecloud.net/go/litesql"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/onlylogins/pkg/users"
)

// ErrQuotaExceeded indicates user may not create more of something.
var ErrQuotaExceeded = errors.New("account quota exceeded")

// ErrAccountStatus indicates user is not in good standing and may not create.
var ErrAccountStatus = errors.New("account not in good standing")

// ItemLimit bounds how many of a single value type (weblinks, usernames,
// passwords, key/value pairs) may be attached to any one document.
const ItemLimit = 100

// ErrItemLimit indicates a document has reached the per-type item cap.
var ErrItemLimit = errors.New("document item limit exceeded")

func enforcements(ldb *litesql.LiteDB) *enforcement {
	return &enforcement{
		ldb: ldb,
	}
}

type enforcement struct {
	ldb *litesql.LiteDB
}

type quota struct {
	standing users.Standing
	limit    int
	count    int
}

func (q *quota) assert() error {
	switch {
	case q.standing == users.Banned:
		return ErrAccountStatus
	case q.count >= q.limit:
		return ErrQuotaExceeded
	default:
		return nil
	}
}

func (e *enforcement) quotas(ctx scope.C, tx *sql.Tx, user users.Identity) error {
	statement := `
	select
		standings.id,
		plans.docs_limit,
		(
			(select count(d.id)
			 from documents d
			 join folders f on f.id = d.folders_id
			 where f.users_id = users.id)
			+
			(select count(vd.id)
			 from vault_documents vd
			 where vd.users_id = users.id)
		)
	from users
		join standings on users.standings_id = standings.id
		join plans on users.plans_id = plans.id
	where
		users.id = ?`

	f := func(scan litesql.ScanFunc) (*quota, error) {
		q := new(quota)
		err := scan(
			&q.standing,
			&q.limit,
			&q.count,
		)
		return q, err
	}

	q, err := litesql.QueryRow(ctx, tx, f, statement, user)
	if err != nil {
		return err
	}

	return q.assert()
}

// items enforces the ItemLimit on each of usernames, weblinks, passwords, and
// key/value pairs. table names are hardcoded in source code.
func (e *enforcement) items(ctx scope.C, tx *sql.Tx, table string, user users.Identity, folder, document string) error {
	statement := `
	select count(t.id)
	from ` + table + ` t
	join documents d on d.id = t.did
	join folders f on f.id = d.folders_id
	where
		f.users_id = ? and
		f.slug = ? and
		d.slug = ?`

	count, err := litesql.QueryRow(ctx, tx, scanCount, statement, user, folder, document)
	if err != nil {
		return err
	}

	if count >= ItemLimit {
		return ErrItemLimit
	}

	return nil
}
