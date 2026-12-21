// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"fmt"
	"time"

	"cattlecloud.net/go/litesql"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

type Vaults interface {
	// metrics
	Count(scope.C) (int, error)

	// maintenance
	Prune(scope.C, time.Duration) (int, error)

	// vaults
	Create(scope.C, *sitecontent.CreateVaultRequest) error
	List(scope.C, users.Identity) ([]*sitecontent.VaultListing, error)
	Get(scope.C, users.Identity, records.VaultsUnique) (*sitecontent.Vault, error)
	Rename(scope.C, *sitecontent.RenameVaultRequest) error
	Delete(scope.C, *sitecontent.DeleteVaultRequest) error

	// membership
	Invite(scope.C, *sitecontent.InviteMemberRequest) error
	Accept(scope.C, *sitecontent.AcceptInvitationRequest) error
	Members(scope.C, users.Identity, records.VaultsUnique) ([]*sitecontent.VaultMember, error)
	Invitations(scope.C, users.Identity) ([]*sitecontent.VaultInvitation, error)
	RemoveMember(scope.C, *sitecontent.RemoveMemberRequest) error

	// documents
	CreateDocument(scope.C, *sitecontent.CreateVaultDocumentRequest) (records.VaultDocumentsAuto, error)
	ListDocuments(scope.C, *sitecontent.ListVaultDocumentsRequest) ([]*sitecontent.VaultDocumentListing, error)
	GetDocument(scope.C, *sitecontent.GetVaultDocumentRequest) (*sitecontent.VaultDocument, error)
	RenameDocument(scope.C, *sitecontent.RenameVaultDocumentRequest) error
	DeleteDocument(scope.C, *sitecontent.DeleteVaultDocumentRequest) error

	// documents > passwords
	CreatePassword(scope.C, *sitecontent.CreateVaultPasswordRequest) (records.VaultPasswordsAuto, error)
	GetPassword(scope.C, *sitecontent.GetVaultPasswordRequest) (*sitecontent.VaultPassword, error)
	ListPasswords(scope.C, *sitecontent.ListVaultPasswordsRequest) ([]*sitecontent.VaultPassword, error)
	UpdatePassword(scope.C, *sitecontent.UpdateVaultPasswordRequest) error
	DeletePassword(scope.C, *sitecontent.DeleteVaultPasswordRequest) error

	// documents > weblinks
	CreateWeblink(scope.C, *sitecontent.CreateVaultWeblinkRequest) (records.VaultWeblinksAuto, error)
	GetWeblink(scope.C, *sitecontent.GetVaultWeblinkRequest) (*sitecontent.VaultWeblink, error)
	ListWeblinks(scope.C, *sitecontent.ListVaultWeblinksRequest) ([]*sitecontent.VaultWeblink, error)
	UpdateWeblink(scope.C, *sitecontent.UpdateVaultWeblinkRequest) error
	DeleteWeblink(scope.C, *sitecontent.DeleteVaultWeblinkRequest) error

	// documents > usernames
	CreateUsername(scope.C, *sitecontent.CreateVaultUsernameRequest) (records.VaultUsernamesAuto, error)
	GetUsername(scope.C, *sitecontent.GetVaultUsernameRequest) (*sitecontent.VaultUsername, error)
	UpdateUsername(scope.C, *sitecontent.UpdateVaultUsernameRequest) error
	DeleteUsername(scope.C, *sitecontent.DeleteVaultUsernameRequest) error

	// documents > keyvals
	CreateKeyval(scope.C, *sitecontent.CreateVaultKeyvalRequest) (records.VaultKeyvalsAuto, error)
	GetKeyval(scope.C, *sitecontent.GetVaultKeyvalRequest) (*sitecontent.VaultKeyval, error)
	UpdateKeyval(scope.C, *sitecontent.UpdateVaultKeyvalRequest) error
	DeleteKeyval(scope.C, *sitecontent.DeleteVaultKeyvalRequest) error

	// documents > note
	CreateNote(scope.C, *sitecontent.CreateVaultNoteRequest) (records.VaultNotesAuto, error)
	GetNote(scope.C, *sitecontent.GetVaultNoteRequest) (*sitecontent.VaultNote, error)
	UpdateNote(scope.C, *sitecontent.UpdateVaultNoteRequest) error
	DeleteNote(scope.C, *sitecontent.DeleteVaultNoteRequest) error
}

type vaultsql struct {
	log *ulog.Log
	enf *enforcement
	ldb *litesql.LiteDB
}

func (s *store) Vaults() Vaults {
	return &vaultsql{
		log: ulog.New("database/vaults"),
		enf: enforcements(s.ldb),
		ldb: s.ldb,
	}
}

func (s *vaultsql) Count(ctx scope.C) (int, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return 0, fmt.Errorf("unable to count vaults: %w", xerr)
	}
	defer done()

	const statement = `select count(id) from vaults`

	return litesql.QueryRow(ctx, tx, scanCount, statement)
}

func (s *vaultsql) Prune(ctx scope.C, age time.Duration) (int, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, xerr
	}
	defer done()

	cutoff := time.Now().Add(-age).Unix()

	const countSQL = `select count(id) from vault_invitations where creation < ?`
	count, cerr := litesql.QueryRow(ctx, tx, scanCount, countSQL, cutoff)
	if cerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to count invitations to prune: %w", cerr)
	}

	const deleteSQL = `delete from vault_invitations where creation < ?`
	if err := s.ldb.Exec(ctx, tx, count, deleteSQL, cutoff); err != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to prune invitations: %w", err)
	}

	return count, tx.Commit()
}

func (s *vaultsql) Create(ctx scope.C, request *sitecontent.CreateVaultRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to create vault: %w", xerr)
	}
	defer done()

	const vaultSQL = `
	insert into vaults (uid, label)
	values (?, ?)`

	vaultID, verr := s.ldb.ExecID(ctx, tx, vaultSQL, request.UID, request.Label)
	if verr != nil {
		return fmt.Errorf("unable to create vault: %w", verr)
	}

	const memberSQL = `
	insert into vault_members (vaults_id, users_id, roles_id, wrapped_key)
	values (?, ?, ?, ?)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, memberSQL,
		vaultID, request.Owner, records.VaultRoleOwner, request.WrappedKey.Unveil(),
	); err != nil {
		return fmt.Errorf("unable to create vault membership: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) List(ctx scope.C, user users.Identity) ([]*sitecontent.VaultListing, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list vaults: %w", xerr)
	}
	defer done()

	const statement = `
	select
		v.uid,
		v.label,
		vm.roles_id
	from vaults v
	join vault_members vm on vm.vaults_id = v.id
	where
		vm.users_id = ?
	order by v.label asc`

	f := func(scan litesql.ScanFunc) (*sitecontent.VaultListing, error) {
		listing := new(sitecontent.VaultListing)
		err := scan(&listing.UID, &listing.Label, &listing.Role)
		return listing, err
	}

	return litesql.QueryRows(ctx, tx, f, statement, user)
}

func (s *vaultsql) Get(ctx scope.C, user users.Identity, uid records.VaultsUnique) (*sitecontent.Vault, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get vault: %w", xerr)
	}
	defer done()

	const statement = `
	select
		v.uid,
		v.label,
		vm.roles_id,
		vm.wrapped_key,
		v.modification
	from vaults v
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vm.users_id = ?`

	f := func(scan litesql.ScanFunc) (*sitecontent.Vault, error) {
		vault := new(sitecontent.Vault)
		var wrappedKey []byte
		var modification int64
		if err := scan(&vault.UID, &vault.Label, &vault.Role, &wrappedKey, &modification); err != nil {
			return nil, err
		}
		vault.WrappedKey = conceal.NewBytes(wrappedKey)
		vault.Modification = time.Unix(modification, 0)
		return vault, nil
	}

	return litesql.QueryRow(ctx, tx, f, statement, uid, user)
}

func (s *vaultsql) Rename(ctx scope.C, request *sitecontent.RenameVaultRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to rename vault: %w", xerr)
	}
	defer done()

	// only an owner of the vault may rename it; the uid (and therefore the
	// URL) is unchanged, so only the label is updated.
	const statement = `
	update vaults
	set label = ?
	where
		uid = ? and
		exists (
			select 1 from vault_members vm
			where
				vm.vaults_id = vaults.id and
				vm.users_id = ? and
				vm.roles_id = ?
		)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Label, request.Vault, request.Owner, records.VaultRoleOwner,
	); err != nil {
		return fmt.Errorf("unable to rename vault: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) Delete(ctx scope.C, request *sitecontent.DeleteVaultRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete vault: %w", xerr)
	}
	defer done()

	// only an owner of the vault may delete it; membership and content are
	// removed via the on-delete-cascade foreign keys.
	const statement = `
	delete from vaults
	where
		uid = ? and
		exists (
			select 1 from vault_members vm
			where
				vm.vaults_id = vaults.id and
				vm.users_id = ? and
				vm.roles_id = ?
		)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.UID, request.User, records.VaultRoleOwner,
	); err != nil {
		return fmt.Errorf("unable to delete vault: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) Invite(ctx scope.C, request *sitecontent.InviteMemberRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to invite member: %w", xerr)
	}
	defer done()

	// the inviter must be an owner of the vault, and cannot invite themself
	const statement = `
	insert into vault_invitations (vaults_id, users_id, roles_id, wrapped_key)
	select v.id, ?, ?, ?
	from vaults v
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vm.users_id = ? and
		vm.roles_id = ? and
		? != ?`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Invitee,
		request.Role,
		request.WrappedKey.Unveil(),
		request.Vault,
		request.Inviter,
		records.VaultRoleOwner,
		request.Inviter,
		request.Invitee,
	); err != nil {
		return fmt.Errorf("unable to invite member: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) Accept(ctx scope.C, request *sitecontent.AcceptInvitationRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to accept invitation: %w", xerr)
	}
	defer done()

	// load the invitation, scoped to the invitee
	const selectSQL = `
	select vaults_id, roles_id
	from vault_invitations
	where
		id = ? and
		users_id = ?`

	type invitation struct {
		vaultID records.VaultsAuto
		role    records.VaultRolesEnum
	}

	f := func(scan litesql.ScanFunc) (invitation, error) {
		var inv invitation
		err := scan(&inv.vaultID, &inv.role)
		return inv, err
	}

	inv, qerr := litesql.QueryRow(ctx, tx, f, selectSQL, request.Invitation, request.Invitee)
	if qerr != nil {
		return fmt.Errorf("unable to accept invitation: %w", qerr)
	}

	const insertSQL = `
	insert into vault_members (vaults_id, users_id, roles_id, wrapped_key)
	values (?, ?, ?, ?)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, insertSQL,
		inv.vaultID, request.Invitee, inv.role, request.WrappedKey.Unveil(),
	); err != nil {
		return fmt.Errorf("unable to accept invitation: %w", err)
	}

	const deleteSQL = `delete from vault_invitations where id = ?`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, deleteSQL, request.Invitation); err != nil {
		return fmt.Errorf("unable to delete invitation: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) Members(ctx scope.C, user users.Identity, uid records.VaultsUnique) ([]*sitecontent.VaultMember, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list members: %w", xerr)
	}
	defer done()

	const statement = `
	select
		u.username,
		u.email,
		vm.roles_id,
		exists (
			select 1 from factors f
			where f.users_id = u.id
		)
	from vault_members vm
	join vaults v on v.id = vm.vaults_id
	join users u on u.id = vm.users_id
	where
		v.uid = ? and
		exists (
			select 1 from vault_members self
			where
				self.vaults_id = v.id and
				self.users_id = ?
		)
	order by u.username asc`

	f := func(scan litesql.ScanFunc) (*sitecontent.VaultMember, error) {
		member := new(sitecontent.VaultMember)
		var twoFactor int
		err := scan(&member.Username, &member.Email, &member.Role, &twoFactor)
		member.TwoFactor = twoFactor == 1
		return member, err
	}

	return litesql.QueryRows(ctx, tx, f, statement, uid, user)
}

func (s *vaultsql) Invitations(ctx scope.C, user users.Identity) ([]*sitecontent.VaultInvitation, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list invitations: %w", xerr)
	}
	defer done()

	const statement = `
	select
		vi.id,
		v.uid,
		v.label,
		vi.roles_id,
		vi.wrapped_key
	from vault_invitations vi
	join vaults v on v.id = vi.vaults_id
	where
		vi.users_id = ?
	order by vi.creation asc`

	f := func(scan litesql.ScanFunc) (*sitecontent.VaultInvitation, error) {
		inv := new(sitecontent.VaultInvitation)
		var wrappedKey []byte
		if err := scan(&inv.ID, &inv.Vault, &inv.Label, &inv.Role, &wrappedKey); err != nil {
			return nil, err
		}
		inv.WrappedKey = conceal.NewBytes(wrappedKey)
		return inv, nil
	}

	return litesql.QueryRows(ctx, tx, f, statement, user)
}

func (s *vaultsql) RemoveMember(ctx scope.C, request *sitecontent.RemoveMemberRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to remove member: %w", xerr)
	}
	defer done()

	// only an owner may remove a member, and an owner cannot remove themself
	const statement = `
	delete from vault_members
	where
		vaults_id in (
			select v.id
			from vaults v
			join vault_members self on self.vaults_id = v.id
			where
				v.uid = ? and
				self.users_id = ? and
				self.roles_id = ?
		) and
		users_id = ? and
		users_id != ?`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Vault,
		request.Owner,
		records.VaultRoleOwner,
		request.Member,
		request.Owner,
	); err != nil {
		return fmt.Errorf("unable to remove member: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) CreateDocument(ctx scope.C, request *sitecontent.CreateVaultDocumentRequest) (records.VaultDocumentsAuto, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, fmt.Errorf("unable to create document: %w", xerr)
	}
	defer done()

	// enforce quota on number of documents (shared pool with personal docs)
	if err := s.enf.quotas(ctx, tx, request.User); err != nil {
		return litesql.ExecFailure, err
	}

	const statement = `
	insert into vault_documents (vaults_id, users_id, label, slug)
	select v.id, ?, ?, ?
	from vaults v
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vm.users_id = ?`

	id, rerr := s.ldb.ExecID(ctx, tx, statement,
		request.User,
		request.Label,
		request.Slug,
		request.Vault,
		request.User,
	)
	if rerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to create document: %w", rerr)
	}

	return records.VaultDocumentsAuto(id), tx.Commit()
}

func (s *vaultsql) ListDocuments(ctx scope.C, request *sitecontent.ListVaultDocumentsRequest) ([]*sitecontent.VaultDocumentListing, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list documents: %w", xerr)
	}
	defer done()

	const statement = `
	select
		vd.id,
		vd.label,
		vd.slug,
		exists(select 1 from vault_weblinks w where w.vdid = vd.id) as has_weblinks,
		exists(select 1 from vault_passwords p where p.vdid = vd.id) as has_passwords
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vm.users_id = ?
	order by vd.slug asc`

	f := func(scan litesql.ScanFunc) (*sitecontent.VaultDocumentListing, error) {
		listing := new(sitecontent.VaultDocumentListing)
		var hasWeblinks, hasPasswords int
		if err := scan(&listing.ID, &listing.Label, &listing.Slug, &hasWeblinks, &hasPasswords); err != nil {
			return nil, err
		}
		listing.HasWeblinks = hasWeblinks > 0
		listing.HasPasswords = hasPasswords > 0
		return listing, nil
	}

	return litesql.QueryRows(ctx, tx, f, statement, request.Vault, request.User)
}

func (s *vaultsql) GetDocument(ctx scope.C, request *sitecontent.GetVaultDocumentRequest) (*sitecontent.VaultDocument, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get document: %w", xerr)
	}
	defer done()

	const docSQL = `
	select
		vd.id,
		vd.label,
		vd.slug,
		vd.modification
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?`

	type row struct {
		ID           records.VaultDocumentsAuto
		Label        string
		Slug         string
		Modification time.Time
	}

	scanDoc := func(scan litesql.ScanFunc) (row, error) {
		var r row
		var modification int64
		if err := scan(&r.ID, &r.Label, &r.Slug, &modification); err != nil {
			return r, err
		}
		r.Modification = time.Unix(modification, 0)
		return r, nil
	}

	doc, derr := litesql.QueryRow(ctx, tx, scanDoc, docSQL, request.Vault, request.Document, request.User)
	if derr != nil {
		return nil, fmt.Errorf("unable to get document: %w", derr)
	}

	const passwordsSQL = `
	select id, v
	from vault_passwords
	where vdid = ?
	order by id asc`

	scanPassword := func(scan litesql.ScanFunc) (*sitecontent.VaultPassword, error) {
		p := new(sitecontent.VaultPassword)
		var v []byte
		if err := scan(&p.ID, &v); err != nil {
			return nil, err
		}
		p.V = conceal.NewBytes(v)
		return p, nil
	}

	passwords, perr := litesql.QueryRows(ctx, tx, scanPassword, passwordsSQL, doc.ID)
	if perr != nil {
		return nil, fmt.Errorf("unable to get passwords: %w", perr)
	}

	const weblinksSQL = `
	select id, v
	from vault_weblinks
	where vdid = ?
	order by id asc`

	scanWeblink := func(scan litesql.ScanFunc) (*sitecontent.VaultWeblink, error) {
		w := new(sitecontent.VaultWeblink)
		var v []byte
		if err := scan(&w.ID, &v); err != nil {
			return nil, err
		}
		w.V = conceal.NewBytes(v)
		return w, nil
	}

	weblinks, werr := litesql.QueryRows(ctx, tx, scanWeblink, weblinksSQL, doc.ID)
	if werr != nil {
		return nil, fmt.Errorf("unable to get weblinks: %w", werr)
	}

	const usernamesSQL = `
	select id, v
	from vault_usernames
	where vdid = ?
	order by id asc`

	scanUsername := func(scan litesql.ScanFunc) (*sitecontent.VaultUsername, error) {
		u := new(sitecontent.VaultUsername)
		var v []byte
		if err := scan(&u.ID, &v); err != nil {
			return nil, err
		}
		u.V = conceal.NewBytes(v)
		return u, nil
	}

	usernames, uerr := litesql.QueryRows(ctx, tx, scanUsername, usernamesSQL, doc.ID)
	if uerr != nil {
		return nil, fmt.Errorf("unable to get usernames: %w", uerr)
	}

	const keyvalsSQL = `
	select id, k, v
	from vault_keyvals
	where vdid = ?
	order by id asc`

	scanKeyval := func(scan litesql.ScanFunc) (*sitecontent.VaultKeyval, error) {
		kv := new(sitecontent.VaultKeyval)
		var k string
		var v []byte
		if err := scan(&kv.ID, &k, &v); err != nil {
			return nil, err
		}
		kv.K = conceal.New(k)
		kv.V = conceal.NewBytes(v)
		return kv, nil
	}

	keyvals, kerr := litesql.QueryRows(ctx, tx, scanKeyval, keyvalsSQL, doc.ID)
	if kerr != nil {
		return nil, fmt.Errorf("unable to get key values: %w", kerr)
	}

	const noteSQL = `
	select id, v
	from vault_notes
	where vdid = ?
	order by id asc
	limit 1`

	scanNote := func(scan litesql.ScanFunc) (*sitecontent.VaultNote, error) {
		n := new(sitecontent.VaultNote)
		var v []byte
		if err := scan(&n.ID, &v); err != nil {
			return nil, err
		}
		n.V = conceal.NewBytes(v)
		return n, nil
	}

	notes, nerr := litesql.QueryRows(ctx, tx, scanNote, noteSQL, doc.ID)
	if nerr != nil {
		return nil, fmt.Errorf("unable to get note: %w", nerr)
	}

	var note *sitecontent.VaultNote
	if len(notes) > 0 {
		note = notes[0]
	}

	return &sitecontent.VaultDocument{
		ID:           doc.ID,
		Label:        doc.Label,
		Slug:         doc.Slug,
		Modification: doc.Modification,
		Weblinks:     weblinks,
		Usernames:    usernames,
		Passwords:    passwords,
		Keyvals:      keyvals,
		Note:         note,
	}, nil
}

func (s *vaultsql) RenameDocument(ctx scope.C, request *sitecontent.RenameVaultDocumentRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to rename document: %w", xerr)
	}
	defer done()

	// locate the document to rename, enforcing membership via a join
	const locateSQL = `
	select vd.id, vd.vaults_id
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?
	limit 1`

	type doc struct {
		ID       records.VaultDocumentsAuto
		VaultsID records.VaultsAuto
	}

	find := func(scan litesql.ScanFunc) (doc, error) {
		var loc doc
		err := scan(&loc.ID, &loc.VaultsID)
		return loc, err
	}

	loc, ferr := litesql.QueryRow(ctx, tx, find, locateSQL,
		request.Vault, request.Document, request.User,
	)
	if ferr != nil {
		return fmt.Errorf("unable to rename document: %w", ferr)
	}

	// refuse to rename onto an existing document in the same vault
	const conflictSQL = `
	select count(id)
	from vault_documents
	where
		vaults_id = ? and
		(label = ? or slug = ?) and
		id != ?`

	count, cerr := litesql.QueryRow(ctx, tx, scanCount, conflictSQL,
		loc.VaultsID, request.Label, request.NewSlug, loc.ID,
	)
	if cerr != nil {
		return fmt.Errorf("unable to rename document: %w", cerr)
	}

	if count > 0 {
		return fmt.Errorf("unable to rename document: %w", ErrDocumentExists)
	}

	const updateSQL = `
	update vault_documents
	set
		label = ?,
		slug = ?,
		modification = unixepoch('now')
	where id = ?`

	if rerr := s.ldb.Exec(ctx, tx, litesql.ExpectOne, updateSQL,
		request.Label,
		request.NewSlug,
		loc.ID,
	); rerr != nil {
		return fmt.Errorf("unable to rename document: %w", rerr)
	}

	return tx.Commit()
}

func (s *vaultsql) DeleteDocument(ctx scope.C, request *sitecontent.DeleteVaultDocumentRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete document: %w", xerr)
	}
	defer done()

	// any member of the vault may delete a document within it
	const statement = `
	delete from vault_documents
	where id in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Vault, request.Document, request.User,
	); err != nil {
		return fmt.Errorf("unable to delete document: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) CreatePassword(ctx scope.C, request *sitecontent.CreateVaultPasswordRequest) (records.VaultPasswordsAuto, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, fmt.Errorf("unable to create password: %w", xerr)
	}
	defer done()

	const statement = `
	insert into vault_passwords (vdid, v)
	select vd.id, ?
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?`

	id, rerr := s.ldb.ExecID(ctx, tx, statement,
		request.Encrypted.Unveil(),
		request.Vault,
		request.Document,
		request.User,
	)
	if rerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to create password: %w", rerr)
	}

	return records.VaultPasswordsAuto(id), tx.Commit()
}

func (s *vaultsql) GetPassword(ctx scope.C, request *sitecontent.GetVaultPasswordRequest) (*sitecontent.VaultPassword, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get password: %w", xerr)
	}
	defer done()

	const statement = `
	select p.id, p.v
	from vault_passwords p
	join vault_documents vd on vd.id = p.vdid
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		p.id = ? and
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?
	limit 1`

	scanPassword := func(scan litesql.ScanFunc) (*sitecontent.VaultPassword, error) {
		p := new(sitecontent.VaultPassword)
		var v []byte
		if err := scan(&p.ID, &v); err != nil {
			return nil, err
		}
		p.V = conceal.NewBytes(v)
		return p, nil
	}

	rows, perr := litesql.QueryRows(ctx, tx, scanPassword, statement,
		request.ID, request.Vault, request.Document, request.User,
	)
	if perr != nil {
		return nil, fmt.Errorf("unable to get password: %w", perr)
	}
	if len(rows) == 0 {
		return nil, nil //nolint:nilnil
	}
	return rows[0], nil
}

func (s *vaultsql) ListPasswords(ctx scope.C, request *sitecontent.ListVaultPasswordsRequest) ([]*sitecontent.VaultPassword, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list passwords: %w", xerr)
	}
	defer done()

	const statement = `
	select p.id, p.v
	from vault_passwords p
	where p.vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)
	order by p.id asc`

	f := func(scan litesql.ScanFunc) (*sitecontent.VaultPassword, error) {
		p := new(sitecontent.VaultPassword)
		var v []byte
		if err := scan(&p.ID, &v); err != nil {
			return nil, err
		}
		p.V = conceal.NewBytes(v)
		return p, nil
	}

	return litesql.QueryRows(ctx, tx, f, statement, request.Vault, request.Document, request.User)
}

func (s *vaultsql) UpdatePassword(ctx scope.C, request *sitecontent.UpdateVaultPasswordRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to update password: %w", xerr)
	}
	defer done()

	const statement = `
	update vault_passwords
	set v = ?
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Encrypted.Unveil(),
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to update password: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) DeletePassword(ctx scope.C, request *sitecontent.DeleteVaultPasswordRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete password: %w", xerr)
	}
	defer done()

	const statement = `
	delete from vault_passwords
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to delete password: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) CreateWeblink(ctx scope.C, request *sitecontent.CreateVaultWeblinkRequest) (records.VaultWeblinksAuto, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, fmt.Errorf("unable to create weblink: %w", xerr)
	}
	defer done()

	const statement = `
	insert into vault_weblinks (vdid, v)
	select vd.id, ?
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?`

	id, rerr := s.ldb.ExecID(ctx, tx, statement,
		request.Encrypted.Unveil(),
		request.Vault,
		request.Document,
		request.User,
	)
	if rerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to create weblink: %w", rerr)
	}

	return records.VaultWeblinksAuto(id), tx.Commit()
}

func (s *vaultsql) GetWeblink(ctx scope.C, request *sitecontent.GetVaultWeblinkRequest) (*sitecontent.VaultWeblink, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get weblink: %w", xerr)
	}
	defer done()

	const statement = `
	select w.id, w.v
	from vault_weblinks w
	join vault_documents vd on vd.id = w.vdid
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		w.id = ? and
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?
	limit 1`

	scanWeblink := func(scan litesql.ScanFunc) (*sitecontent.VaultWeblink, error) {
		w := new(sitecontent.VaultWeblink)
		var v []byte
		if err := scan(&w.ID, &v); err != nil {
			return nil, err
		}
		w.V = conceal.NewBytes(v)
		return w, nil
	}

	rows, werr := litesql.QueryRows(ctx, tx, scanWeblink, statement,
		request.ID, request.Vault, request.Document, request.User,
	)
	if werr != nil {
		return nil, fmt.Errorf("unable to get weblink: %w", werr)
	}
	if len(rows) == 0 {
		return nil, nil //nolint:nilnil
	}
	return rows[0], nil
}

func (s *vaultsql) ListWeblinks(ctx scope.C, request *sitecontent.ListVaultWeblinksRequest) ([]*sitecontent.VaultWeblink, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to list weblinks: %w", xerr)
	}
	defer done()

	const statement = `
	select w.id, w.v
	from vault_weblinks w
	where w.vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)
	order by w.id asc`

	f := func(scan litesql.ScanFunc) (*sitecontent.VaultWeblink, error) {
		w := new(sitecontent.VaultWeblink)
		var v []byte
		if err := scan(&w.ID, &v); err != nil {
			return nil, err
		}
		w.V = conceal.NewBytes(v)
		return w, nil
	}

	return litesql.QueryRows(ctx, tx, f, statement, request.Vault, request.Document, request.User)
}

func (s *vaultsql) UpdateWeblink(ctx scope.C, request *sitecontent.UpdateVaultWeblinkRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to update weblink: %w", xerr)
	}
	defer done()

	const statement = `
	update vault_weblinks
	set v = ?
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Encrypted.Unveil(),
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to update weblink: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) DeleteWeblink(ctx scope.C, request *sitecontent.DeleteVaultWeblinkRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete weblink: %w", xerr)
	}
	defer done()

	const statement = `
	delete from vault_weblinks
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to delete weblink: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) CreateUsername(ctx scope.C, request *sitecontent.CreateVaultUsernameRequest) (records.VaultUsernamesAuto, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, fmt.Errorf("unable to create username: %w", xerr)
	}
	defer done()

	const statement = `
	insert into vault_usernames (vdid, v)
	select vd.id, ?
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?`

	id, rerr := s.ldb.ExecID(ctx, tx, statement,
		request.Encrypted.Unveil(),
		request.Vault,
		request.Document,
		request.User,
	)
	if rerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to create username: %w", rerr)
	}

	return records.VaultUsernamesAuto(id), tx.Commit()
}

func (s *vaultsql) GetUsername(ctx scope.C, request *sitecontent.GetVaultUsernameRequest) (*sitecontent.VaultUsername, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get username: %w", xerr)
	}
	defer done()

	const statement = `
	select u.id, u.v
	from vault_usernames u
	join vault_documents vd on vd.id = u.vdid
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		u.id = ? and
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?
	limit 1`

	scanUsername := func(scan litesql.ScanFunc) (*sitecontent.VaultUsername, error) {
		u := new(sitecontent.VaultUsername)
		var v []byte
		if err := scan(&u.ID, &v); err != nil {
			return nil, err
		}
		u.V = conceal.NewBytes(v)
		return u, nil
	}

	rows, uerr := litesql.QueryRows(ctx, tx, scanUsername, statement,
		request.ID, request.Vault, request.Document, request.User,
	)
	if uerr != nil {
		return nil, fmt.Errorf("unable to get username: %w", uerr)
	}
	if len(rows) == 0 {
		return nil, nil //nolint:nilnil
	}
	return rows[0], nil
}

func (s *vaultsql) UpdateUsername(ctx scope.C, request *sitecontent.UpdateVaultUsernameRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to update username: %w", xerr)
	}
	defer done()

	const statement = `
	update vault_usernames
	set v = ?
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Encrypted.Unveil(),
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to update username: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) DeleteUsername(ctx scope.C, request *sitecontent.DeleteVaultUsernameRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete username: %w", xerr)
	}
	defer done()

	const statement = `
	delete from vault_usernames
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to delete username: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) CreateKeyval(ctx scope.C, request *sitecontent.CreateVaultKeyvalRequest) (records.VaultKeyvalsAuto, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, fmt.Errorf("unable to create key value: %w", xerr)
	}
	defer done()

	const statement = `
	insert into vault_keyvals (vdid, k, v)
	select vd.id, ?, ?
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?`

	id, rerr := s.ldb.ExecID(ctx, tx, statement,
		request.Key,
		request.Encrypted.Unveil(),
		request.Vault,
		request.Document,
		request.User,
	)
	if rerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to create key value: %w", rerr)
	}

	return records.VaultKeyvalsAuto(id), tx.Commit()
}

func (s *vaultsql) GetKeyval(ctx scope.C, request *sitecontent.GetVaultKeyvalRequest) (*sitecontent.VaultKeyval, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get key value: %w", xerr)
	}
	defer done()

	const statement = `
	select kv.id, kv.k, kv.v
	from vault_keyvals kv
	join vault_documents vd on vd.id = kv.vdid
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		kv.id = ? and
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?
	limit 1`

	scanKeyval := func(scan litesql.ScanFunc) (*sitecontent.VaultKeyval, error) {
		kv := new(sitecontent.VaultKeyval)
		var k string
		var v []byte
		if err := scan(&kv.ID, &k, &v); err != nil {
			return nil, err
		}
		kv.K = conceal.New(k)
		kv.V = conceal.NewBytes(v)
		return kv, nil
	}

	rows, kerr := litesql.QueryRows(ctx, tx, scanKeyval, statement,
		request.ID, request.Vault, request.Document, request.User,
	)
	if kerr != nil {
		return nil, fmt.Errorf("unable to get key value: %w", kerr)
	}
	if len(rows) == 0 {
		return nil, nil //nolint:nilnil
	}
	return rows[0], nil
}

func (s *vaultsql) UpdateKeyval(ctx scope.C, request *sitecontent.UpdateVaultKeyvalRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to update key value: %w", xerr)
	}
	defer done()

	const statement = `
	update vault_keyvals
	set k = ?, v = ?
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Key,
		request.Encrypted.Unveil(),
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to update key value: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) DeleteKeyval(ctx scope.C, request *sitecontent.DeleteVaultKeyvalRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete key value: %w", xerr)
	}
	defer done()

	const statement = `
	delete from vault_keyvals
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to delete key value: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) CreateNote(ctx scope.C, request *sitecontent.CreateVaultNoteRequest) (records.VaultNotesAuto, error) {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return litesql.TxFailure, fmt.Errorf("unable to create note: %w", xerr)
	}
	defer done()

	const statement = `
	insert into vault_notes (vdid, v)
	select vd.id, ?
	from vault_documents vd
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?`

	id, rerr := s.ldb.ExecID(ctx, tx, statement,
		request.Encrypted.Unveil(),
		request.Vault,
		request.Document,
		request.User,
	)
	if rerr != nil {
		return litesql.ExecFailure, fmt.Errorf("unable to create note: %w", rerr)
	}

	return records.VaultNotesAuto(id), tx.Commit()
}

func (s *vaultsql) GetNote(ctx scope.C, request *sitecontent.GetVaultNoteRequest) (*sitecontent.VaultNote, error) {
	tx, done, xerr := s.ldb.StartRead(ctx)
	if xerr != nil {
		return nil, fmt.Errorf("unable to get note: %w", xerr)
	}
	defer done()

	const statement = `
	select n.id, n.v
	from vault_notes n
	join vault_documents vd on vd.id = n.vdid
	join vaults v on v.id = vd.vaults_id
	join vault_members vm on vm.vaults_id = v.id
	where
		v.uid = ? and
		vd.slug = ? and
		vm.users_id = ?
	limit 1`

	scanNote := func(scan litesql.ScanFunc) (*sitecontent.VaultNote, error) {
		n := new(sitecontent.VaultNote)
		var v []byte
		if err := scan(&n.ID, &v); err != nil {
			return nil, err
		}
		n.V = conceal.NewBytes(v)
		return n, nil
	}

	rows, nerr := litesql.QueryRows(ctx, tx, scanNote, statement,
		request.Vault, request.Document, request.User,
	)
	if nerr != nil {
		return nil, fmt.Errorf("unable to get note: %w", nerr)
	}
	if len(rows) == 0 {
		return nil, nil //nolint:nilnil
	}
	return rows[0], nil
}

func (s *vaultsql) UpdateNote(ctx scope.C, request *sitecontent.UpdateVaultNoteRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to update note: %w", xerr)
	}
	defer done()

	const statement = `
	update vault_notes
	set v = ?
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.Encrypted.Unveil(),
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to update note: %w", err)
	}

	return tx.Commit()
}

func (s *vaultsql) DeleteNote(ctx scope.C, request *sitecontent.DeleteVaultNoteRequest) error {
	tx, done, xerr := s.ldb.StartWrite(ctx)
	if xerr != nil {
		return fmt.Errorf("unable to delete note: %w", xerr)
	}
	defer done()

	const statement = `
	delete from vault_notes
	where id = ? and vdid in (
		select vd.id
		from vault_documents vd
		join vaults v on v.id = vd.vaults_id
		join vault_members vm on vm.vaults_id = v.id
		where
			v.uid = ? and
			vd.slug = ? and
			vm.users_id = ?
	)`

	if err := s.ldb.Exec(ctx, tx, litesql.ExpectOne, statement,
		request.ID,
		request.Vault,
		request.Document,
		request.User,
	); err != nil {
		return fmt.Errorf("unable to delete note: %w", err)
	}

	return tx.Commit()
}
