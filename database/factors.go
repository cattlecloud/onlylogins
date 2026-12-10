// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"fmt"
	"time"

	"cattlecloud.net/go/litesql"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

type Factors interface {
	// List returns the enrolled factors for a user, without their secrets.
	List(scope.C, users.Identity) ([]*users.Factor, error)

	// Secrets returns the enrolled factors for a user, including decrypted
	// secrets, for verifying a login code.
	Secrets(scope.C, users.Identity) ([]users.FactorSecret, error)

	// Add enrolls a new factor for the user. secret is the plaintext base32
	// TOTP secret, which is encrypted with the bound cypher before storage.
	Add(scope.C, users.Identity, string, *conceal.Text) error

	// Remove deletes a factor owned by the user.
	Remove(scope.C, users.Identity, records.FactorsAuto) error

	// Touch refreshes the last_used timestamp of a factor owned by the user.
	Touch(scope.C, users.Identity, records.FactorsAuto) error
}

type factorsql struct {
	log    *ulog.Log
	ldb    *litesql.LiteDB
	cypher encrypt.Cypher
}

func (s *store) Factors(cypher encrypt.Cypher) Factors {
	return &factorsql{
		log:    ulog.New("database/factors"),
		ldb:    s.ldb,
		cypher: cypher,
	}
}

func (s *factorsql) List(ctx scope.C, id users.Identity) ([]*users.Factor, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list second factors: %w", xerr)
	}
	defer done()

	const statement = `
	select
		id, label, last_used
	from factors
	where
		users_id = ?
	order by id asc`

	f := func(scan litesql.ScanFunc) (*users.Factor, error) {
		factor := new(users.Factor)
		var lastUsed int64
		if err := scan(&factor.ID, &factor.Label, &lastUsed); err != nil {
			return nil, err
		}
		if lastUsed > 0 {
			factor.LastUsed = time.Unix(lastUsed, 0)
		}
		return factor, nil
	}

	return litesql.QueryRows(ctx, tx, f, statement, id)
}

func (s *factorsql) Secrets(ctx scope.C, id users.Identity) ([]users.FactorSecret, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to read second factor secrets: %w", xerr)
	}
	defer done()

	const statement = `
	select
		id, secret
	from factors
	where
		users_id = ?
	order by id asc`

	f := func(scan litesql.ScanFunc) (users.FactorSecret, error) {
		var factor users.FactorSecret
		var ciphertext []byte
		if err := scan(&factor.ID, &ciphertext); err != nil {
			return users.FactorSecret{}, err
		}

		plaintext, derr := s.cypher.Decrypt(conceal.NewBytes(ciphertext))
		if derr != nil {
			return users.FactorSecret{}, fmt.Errorf("unable to decrypt second factor secret: %w", derr)
		}
		factor.Secret = plaintext
		return factor, nil
	}

	return litesql.QueryRows(ctx, tx, f, statement, id)
}

func (s *factorsql) Add(ctx scope.C, id users.Identity, label string, secret *conceal.Text) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to add second factor: %w", xerr)
	}
	defer done()

	ciphertext, berr := s.cypher.Encrypt(secret)
	if berr != nil {
		return fmt.Errorf("unable to encrypt second factor secret: %w", berr)
	}

	const statement = `
	insert into factors (
		users_id, label, secret
	) values (
		?, ?, ?
	)`

	if _, err := s.ldb.ExecID(ctx, tx, statement, id, label, ciphertext.Unveil()); err != nil {
		return fmt.Errorf("unable to add second factor: %w", err)
	}

	return tx.Commit()
}

func (s *factorsql) Remove(ctx scope.C, id users.Identity, factorID records.FactorsAuto) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to remove second factor: %w", xerr)
	}
	defer done()

	const statement = `
	delete from factors
	where
		id = ? and
		users_id = ?`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement, factorID, id); err != nil {
		return fmt.Errorf("unable to remove second factor: %w", err)
	}

	return tx.Commit()
}

func (s *factorsql) Touch(ctx scope.C, id users.Identity, factorID records.FactorsAuto) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to touch second factor: %w", xerr)
	}
	defer done()

	const statement = `
	update factors set
		last_used = unixepoch('now')
	where
		id = ? and
		users_id = ?`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement, factorID, id); err != nil {
		return fmt.Errorf("unable to touch second factor: %w", err)
	}

	return tx.Commit()
}
