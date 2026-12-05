// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"database/sql"
	"errors"
	"fmt"

	"cattlecloud.net/go/litesql"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/pkg/users"
)

// Device identifies a stored client device. Only the ID is needed by callers;
// the cookie and fingerprint digests are matched inside the queries themselves.
type Device struct {
	ID litesql.ID
}

type Devices interface {
	// ByCookie returns the device matching the given cookie digest, or nil
	// when no such device is recorded for the user.
	ByCookie(scope.C, users.Identity, []byte) (*Device, error)

	// ByFingerprint returns the device matching the given fingerprint digest,
	// or nil when no such device is recorded for the user.
	ByFingerprint(scope.C, users.Identity, []byte) (*Device, error)

	// Insert records a new device for the user. cookie and fingerprint are the
	// sha256 digests described in the schema; description is human-readable.
	Insert(scope.C, users.Identity, []byte, []byte, string) error

	// Touch refreshes an existing device, updating its cookie and fingerprint
	// digests, description, and last_seen timestamp.
	Touch(scope.C, users.Identity, litesql.ID, []byte, []byte, string) error
}

type devicessql struct {
	log *ulog.Log
	ldb *litesql.LiteDB
}

func (s *store) Devices() Devices {
	return &devicessql{
		log: ulog.New("database/devices"),
		ldb: s.ldb,
	}
}

func (s *devicessql) ByCookie(ctx scope.C, id users.Identity, cookie []byte) (*Device, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to lookup device: %w", xerr)
	}
	defer done()

	const statement = `
	select id
	from devices
	where
		users_id = ? and
		cookie = ?
	limit 1`

	f := func(scan litesql.ScanFunc) (*Device, error) {
		var d Device
		err := scan(&d.ID)
		return &d, err
	}

	d, err := litesql.QueryRow(ctx, tx, f, statement, id, cookie)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("unable to lookup device: %w", err)
	}
	return d, nil
}

func (s *devicessql) ByFingerprint(ctx scope.C, id users.Identity, fingerprint []byte) (*Device, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to lookup device: %w", xerr)
	}
	defer done()

	const statement = `
	select id
	from devices
	where
		users_id = ? and
		fingerprint = ?
	limit 1`

	f := func(scan litesql.ScanFunc) (*Device, error) {
		var d Device
		err := scan(&d.ID)
		return &d, err
	}

	d, err := litesql.QueryRow(ctx, tx, f, statement, id, fingerprint)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("unable to lookup device: %w", err)
	}
	return d, nil
}

func (s *devicessql) Insert(ctx scope.C, id users.Identity, cookie, fingerprint []byte, description string) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to insert device: %w", xerr)
	}
	defer done()

	const statement = `
	insert into devices (
		users_id, cookie, fingerprint, description, first_seen, last_seen
	) values (
		?, ?, ?, ?, unixepoch('now'), unixepoch('now')
	)`

	if _, err := s.ldb.ExecID(ctx, tx, statement, id, cookie, fingerprint, description); err != nil {
		return fmt.Errorf("unable to insert device: %w", err)
	}

	return tx.Commit()
}

func (s *devicessql) Touch(ctx scope.C, id users.Identity, deviceID litesql.ID, cookie, fingerprint []byte, description string) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to touch device: %w", xerr)
	}
	defer done()

	const statement = `
	update devices set
		cookie = ?,
		fingerprint = ?,
		description = ?,
		last_seen = unixepoch('now')
	where
		id = ? and
		users_id = ?`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement, cookie, fingerprint, description, deviceID, id); err != nil {
		return fmt.Errorf("unable to touch device: %w", err)
	}

	return tx.Commit()
}
