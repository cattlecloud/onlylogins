// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"fmt"
	"testing"

	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/pkg/codes"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/totp"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

func TestVaults_Count(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	count, err := v.Count(ctx)
	must.NoError(t, err)
	must.Zero(t, count)

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)
	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	cerr := v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        records.VaultsUnique(codes.New()),
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	})
	must.NoError(t, cerr)

	count, err = v.Count(ctx)
	must.NoError(t, err)
	must.One(t, count)
}

func TestVaults_Delete(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	stranger, _ := insertPassphraseUser(t, ctx, db, "stranger", "stranger-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	cerr := v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	})
	must.NoError(t, cerr)

	// a non-owner cannot delete the vault
	derr := v.Delete(ctx, &sitecontent.DeleteVaultRequest{
		UID:  uid,
		User: stranger,
	})
	must.Error(t, derr)

	// the owner can delete the vault
	derr = v.Delete(ctx, &sitecontent.DeleteVaultRequest{
		UID:  uid,
		User: owner,
	})
	must.NoError(t, derr)

	// the vault and its membership are gone
	count, cerr := v.Count(ctx)
	must.NoError(t, cerr)
	must.Zero(t, count)

	list, lerr := v.List(ctx, owner)
	must.NoError(t, lerr)
	must.Len(t, 0, list)
}

func TestVaults_RemoveMember(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()
	server := mocks.NewTestCypher()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	member, memberKey := insertPassphraseUser(t, ctx, db, "member", "member-passphrase-123")
	stranger, _ := insertPassphraseUser(t, ctx, db, "stranger", "stranger-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)
	memberCypher := encrypt.New(memberKey)

	// owner creates a vault and invites the member, who accepts
	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	serverWrapped, werr := encrypt.Wrap(vk, server.Cypher())
	must.NoError(t, werr)
	must.NoError(t, v.Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    owner,
		Invitee:    member,
		Role:       records.VaultRoleMember,
		WrappedKey: serverWrapped,
	}))

	invitations, ierr := v.Invitations(ctx, member)
	must.NoError(t, ierr)
	must.Len(t, 1, invitations)
	acceptedVK, aerr := encrypt.Unwrap(invitations[0].WrappedKey, server.Cypher())
	must.NoError(t, aerr)
	memberWrapped, werr := encrypt.Wrap(acceptedVK, memberCypher)
	must.NoError(t, werr)
	must.NoError(t, v.Accept(ctx, &sitecontent.AcceptInvitationRequest{
		Invitation: invitations[0].ID,
		Invitee:    member,
		WrappedKey: memberWrapped,
	}))

	members, merr := v.Members(ctx, owner, uid)
	must.NoError(t, merr)
	must.Len(t, 2, members)

	// a non-owner cannot remove a member
	derr := v.RemoveMember(ctx, &sitecontent.RemoveMemberRequest{
		Vault:  uid,
		Owner:  stranger,
		Member: member,
	})
	must.Error(t, derr)

	// the owner cannot remove themself
	derr = v.RemoveMember(ctx, &sitecontent.RemoveMemberRequest{
		Vault:  uid,
		Owner:  owner,
		Member: owner,
	})
	must.Error(t, derr)

	// the owner removes the member
	derr = v.RemoveMember(ctx, &sitecontent.RemoveMemberRequest{
		Vault:  uid,
		Owner:  owner,
		Member: member,
	})
	must.NoError(t, derr)

	members, merr = v.Members(ctx, owner, uid)
	must.NoError(t, merr)
	must.Len(t, 1, members)
	must.Eq(t, "owner", members[0].Username)
	must.Eq(t, "owner@example.com", members[0].Email)
}

func TestVaults_MembersTwoFactor(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	server := mocks.NewTestCypher()
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	member, memberKey := insertPassphraseUser(t, ctx, db, "member", "member-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)
	memberCypher := encrypt.New(memberKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)
	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	serverWrapped, werr := encrypt.Wrap(vk, server.Cypher())
	must.NoError(t, werr)
	must.NoError(t, v.Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    owner,
		Invitee:    member,
		Role:       records.VaultRoleMember,
		WrappedKey: serverWrapped,
	}))
	invitations, ierr := v.Invitations(ctx, member)
	must.NoError(t, ierr)
	must.Len(t, 1, invitations)
	acceptedVK, aerr := encrypt.Unwrap(invitations[0].WrappedKey, server.Cypher())
	must.NoError(t, aerr)
	memberWrapped, werr := encrypt.Wrap(acceptedVK, memberCypher)
	must.NoError(t, werr)
	must.NoError(t, v.Accept(ctx, &sitecontent.AcceptInvitationRequest{
		Invitation: invitations[0].ID,
		Invitee:    member,
		WrappedKey: memberWrapped,
	}))

	byName := func() map[string]*sitecontent.VaultMember {
		t.Helper()
		members, merr := v.Members(ctx, owner, uid)
		must.NoError(t, merr)
		must.Len(t, 2, members)
		out := make(map[string]*sitecontent.VaultMember, len(members))
		for _, m := range members {
			out[m.Username] = m
		}
		return out
	}

	// neither member has enrolled a factor yet
	members := byName()
	must.False(t, members["owner"].TwoFactor)
	must.False(t, members["member"].TwoFactor)

	// enrolling multiple factors still yields one row and reports enabled
	factors := db.Factors(server.Cypher())
	must.NoError(t, factors.Add(ctx, member, "phone", totp.Secret()))
	must.NoError(t, factors.Add(ctx, member, "tablet", totp.Secret()))
	members = byName()
	must.False(t, members["owner"].TwoFactor)
	must.True(t, members["member"].TwoFactor)

	// removing one factor leaves the indicator enabled
	list, lerr := factors.List(ctx, member)
	must.NoError(t, lerr)
	must.Len(t, 2, list)
	must.NoError(t, factors.Remove(ctx, member, list[0].ID))
	members = byName()
	must.True(t, members["member"].TwoFactor)

	// removing the last factor turns the indicator off
	must.NoError(t, factors.Remove(ctx, member, list[1].ID))
	members = byName()
	must.False(t, members["member"].TwoFactor)
}

func TestVaults_InviteSelf(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()
	server := mocks.NewTestCypher()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	// the owner cannot invite themself
	serverWrapped, werr := encrypt.Wrap(vk, server.Cypher())
	must.NoError(t, werr)
	ierr := v.Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    owner,
		Invitee:    owner,
		Role:       records.VaultRoleOwner,
		WrappedKey: serverWrapped,
	})
	must.Error(t, ierr)

	// no invitation was created
	invitations, ierr := v.Invitations(ctx, owner)
	must.NoError(t, ierr)
	must.Len(t, 0, invitations)
}

func TestVaults_DeleteDocument(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	stranger, _ := insertPassphraseUser(t, ctx, db, "stranger", "stranger-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	// owner creates a document within the vault
	_, derr := v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "Bank",
		Slug:  "bank",
	})
	must.NoError(t, derr)

	// a non-member cannot delete the document
	derr = v.DeleteDocument(ctx, &sitecontent.DeleteVaultDocumentRequest{
		User:     stranger,
		Vault:    uid,
		Document: "bank",
	})
	must.Error(t, derr)

	// the owner deletes the document
	must.NoError(t, v.DeleteDocument(ctx, &sitecontent.DeleteVaultDocumentRequest{
		User:     owner,
		Vault:    uid,
		Document: "bank",
	}))

	docs, lerr := v.ListDocuments(ctx, &sitecontent.ListVaultDocumentsRequest{
		User:  owner,
		Vault: uid,
	})
	must.NoError(t, lerr)
	must.Len(t, 0, docs)
}

func TestVaults_Items(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)
	vaultKey := encrypt.New(vk)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	_, derr := v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "Bank",
		Slug:  "bank",
	})
	must.NoError(t, derr)

	// create one of every item type, encrypted with the vault key
	must.NoError(t, func() error {
		c, err := vaultKey.Encrypt(conceal.New("https://example.com"))
		if err != nil {
			return err
		}
		_, err = v.CreateWeblink(ctx, &sitecontent.CreateVaultWeblinkRequest{
			User: owner, Vault: uid, Document: "bank", URL: "https://example.com", Encrypted: c,
		})
		return err
	}())
	must.NoError(t, func() error {
		c, err := vaultKey.Encrypt(conceal.New("alice"))
		if err != nil {
			return err
		}
		_, err = v.CreateUsername(ctx, &sitecontent.CreateVaultUsernameRequest{
			User: owner, Vault: uid, Document: "bank", Username: "alice", Encrypted: c,
		})
		return err
	}())
	must.NoError(t, func() error {
		c, err := vaultKey.Encrypt(conceal.New("secret-value"))
		if err != nil {
			return err
		}
		_, err = v.CreateKeyval(ctx, &sitecontent.CreateVaultKeyvalRequest{
			User: owner, Vault: uid, Document: "bank", Key: "api-key", Encrypted: c,
		})
		return err
	}())
	must.NoError(t, func() error {
		c, err := vaultKey.Encrypt(conceal.New("remember the milk"))
		if err != nil {
			return err
		}
		_, err = v.CreateNote(ctx, &sitecontent.CreateVaultNoteRequest{
			User: owner, Vault: uid, Document: "bank", Encrypted: c,
		})
		return err
	}())

	doc, derr := v.GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User: owner, Vault: uid, Document: "bank",
	})
	must.NoError(t, derr)

	must.Len(t, 1, doc.Weblinks)
	must.Eq(t, "https://example.com", doc.Weblinks[0].Unlock(vaultKey))
	must.Len(t, 1, doc.Usernames)
	must.Eq(t, "alice", doc.Usernames[0].Unlock(vaultKey))
	must.Len(t, 1, doc.Keyvals)
	must.Eq(t, "api-key", doc.Keyvals[0].K.Unveil())
	must.Eq(t, "secret-value", doc.Keyvals[0].Unlock(vaultKey))
	must.NotNil(t, doc.Note)
	must.Eq(t, "remember the milk", doc.Note.Unlock(vaultKey))

	// delete every item type
	must.NoError(t, v.DeleteWeblink(ctx, &sitecontent.DeleteVaultWeblinkRequest{
		ID: doc.Weblinks[0].ID, User: owner, Vault: uid, Document: "bank",
	}))
	must.NoError(t, v.DeleteUsername(ctx, &sitecontent.DeleteVaultUsernameRequest{
		ID: doc.Usernames[0].ID, User: owner, Vault: uid, Document: "bank",
	}))
	must.NoError(t, v.DeleteKeyval(ctx, &sitecontent.DeleteVaultKeyvalRequest{
		ID: doc.Keyvals[0].ID, User: owner, Vault: uid, Document: "bank",
	}))
	must.NoError(t, v.DeleteNote(ctx, &sitecontent.DeleteVaultNoteRequest{
		ID: doc.Note.ID, User: owner, Vault: uid, Document: "bank",
	}))

	doc, derr = v.GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User: owner, Vault: uid, Document: "bank",
	})
	must.NoError(t, derr)
	must.Len(t, 0, doc.Weblinks)
	must.Len(t, 0, doc.Usernames)
	must.Len(t, 0, doc.Keyvals)
	must.Nil(t, doc.Note)
}

func TestVaults_CreateDocument_Quota(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	// fill the free-plan document limit with vault documents
	for i := range 256 {
		_, err := v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
			User:  owner,
			Vault: uid,
			Label: fmt.Sprintf("doc-%03d", i),
			Slug:  fmt.Sprintf("doc-%03d", i),
		})
		must.NoError(t, err)
	}

	// the next vault document exceeds the plan limit
	_, err := v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "overflow",
		Slug:  "overflow",
	})
	must.ErrorIs(t, err, ErrQuotaExceeded)
}

func TestVaults_CreateDocument_SharedQuota(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	// 255 personal documents + 1 vault document reaches the shared limit
	for i := range 255 {
		insertDocument(t, ctx, db, owner, fmt.Sprintf("personal-%03d", i))
	}
	_, err := v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "bank",
		Slug:  "bank",
	})
	must.NoError(t, err)

	// the shared pool is exhausted, so another vault document is refused
	_, err = v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "overflow",
		Slug:  "overflow",
	})
	must.ErrorIs(t, err, ErrQuotaExceeded)
}

func TestVaults_Rename(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	stranger, _ := insertPassphraseUser(t, ctx, db, "stranger", "stranger-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	// a non-owner cannot rename the vault
	rerr := v.Rename(ctx, &sitecontent.RenameVaultRequest{
		Vault: uid,
		Owner: stranger,
		Label: "Hacked",
	})
	must.Error(t, rerr)

	// the owner renames the vault
	must.NoError(t, v.Rename(ctx, &sitecontent.RenameVaultRequest{
		Vault: uid,
		Owner: owner,
		Label: "Household",
	}))

	vault, gerr := v.Get(ctx, owner, uid)
	must.NoError(t, gerr)
	must.Eq(t, "Household", vault.Label)
}

func TestVaults_RenameDocument(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	v := db.Vaults()
	server := mocks.NewTestCypher()

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	member, memberKey := insertPassphraseUser(t, ctx, db, "member", "member-passphrase-123")
	stranger, _ := insertPassphraseUser(t, ctx, db, "stranger", "stranger-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)
	memberCypher := encrypt.New(memberKey)

	// owner creates a vault and a document, then invites the member
	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	must.NoError(t, v.Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	}))

	_, derr := v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "Bank",
		Slug:  "bank",
	})
	must.NoError(t, derr)

	serverWrapped, werr := encrypt.Wrap(vk, server.Cypher())
	must.NoError(t, werr)
	must.NoError(t, v.Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    owner,
		Invitee:    member,
		Role:       records.VaultRoleMember,
		WrappedKey: serverWrapped,
	}))
	invitations, ierr := v.Invitations(ctx, member)
	must.NoError(t, ierr)
	acceptedVK, aerr := encrypt.Unwrap(invitations[0].WrappedKey, server.Cypher())
	must.NoError(t, aerr)
	memberWrapped, werr := encrypt.Wrap(acceptedVK, memberCypher)
	must.NoError(t, werr)
	must.NoError(t, v.Accept(ctx, &sitecontent.AcceptInvitationRequest{
		Invitation: invitations[0].ID,
		Invitee:    member,
		WrappedKey: memberWrapped,
	}))

	// a non-member cannot rename the document
	rerr := v.RenameDocument(ctx, &sitecontent.RenameVaultDocumentRequest{
		User: stranger, Vault: uid, Document: "bank", Label: "Hacked", NewSlug: "hacked",
	})
	must.Error(t, rerr)

	// the member renames the document
	must.NoError(t, v.RenameDocument(ctx, &sitecontent.RenameVaultDocumentRequest{
		User: member, Vault: uid, Document: "bank", Label: "Banking", NewSlug: "banking",
	}))

	doc, gerr := v.GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User: owner, Vault: uid, Document: "banking",
	})
	must.NoError(t, gerr)
	must.Eq(t, "Banking", doc.Label)

	// create a second document and try to rename onto it -> conflict
	_, derr = v.CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  owner,
		Vault: uid,
		Label: "Savings",
		Slug:  "savings",
	})
	must.NoError(t, derr)

	rerr = v.RenameDocument(ctx, &sitecontent.RenameVaultDocumentRequest{
		User: owner, Vault: uid, Document: "banking", Label: "Savings", NewSlug: "savings",
	})
	must.ErrorIs(t, rerr, ErrDocumentExists)
}

func TestVaults_Lifecycle(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)
	server := mocks.NewTestCypher()
	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	member, memberKey := insertPassphraseUser(t, ctx, db, "member", "member-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)
	memberCypher := encrypt.New(memberKey)

	// create a vault owned by owner
	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	cerr := db.Vaults().Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	})
	must.NoError(t, cerr)

	// owner sees the vault in their list
	list, lerr := db.Vaults().List(ctx, owner)
	must.NoError(t, lerr)
	must.Len(t, 1, list)
	must.Eq(t, uid, list[0].UID)
	must.Eq(t, "Family", list[0].Label)
	must.Eq(t, records.VaultRoleOwner, list[0].Role)

	// owner can get the vault and unwrap the vault key
	vault, gerr := db.Vaults().Get(ctx, owner, uid)
	must.NoError(t, gerr)
	must.Eq(t, records.VaultRoleOwner, vault.Role)
	recovered, uerr := encrypt.Unwrap(vault.WrappedKey, ownerCypher)
	must.NoError(t, uerr)
	must.Eq(t, vk.Unveil(), recovered.Unveil())

	// invite member (vault key wrapped with the server cypher)
	serverWrapped, werr := encrypt.Wrap(vk, server.Cypher())
	must.NoError(t, werr)
	ierr := db.Vaults().Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    owner,
		Invitee:    member,
		Role:       records.VaultRoleMember,
		WrappedKey: serverWrapped,
	})
	must.NoError(t, ierr)

	// member sees the pending invitation
	invitations, inerr := db.Vaults().Invitations(ctx, member)
	must.NoError(t, inerr)
	must.Len(t, 1, invitations)
	must.Eq(t, uid, invitations[0].Vault)
	must.Eq(t, "Family", invitations[0].Label)
	must.Eq(t, records.VaultRoleMember, invitations[0].Role)

	// member accepts: unwrap the server key, rewrap with the member key
	acceptedVK, aerr := encrypt.Unwrap(invitations[0].WrappedKey, server.Cypher())
	must.NoError(t, aerr)
	memberWrapped, werr := encrypt.Wrap(acceptedVK, memberCypher)
	must.NoError(t, werr)
	acerr := db.Vaults().Accept(ctx, &sitecontent.AcceptInvitationRequest{
		Invitation: invitations[0].ID,
		Invitee:    member,
		WrappedKey: memberWrapped,
	})
	must.NoError(t, acerr)

	// invitation is consumed, member now lists the vault
	invitations, inerr = db.Vaults().Invitations(ctx, member)
	must.NoError(t, inerr)
	must.Len(t, 0, invitations)

	list, lerr = db.Vaults().List(ctx, member)
	must.NoError(t, lerr)
	must.Len(t, 1, list)
	must.Eq(t, records.VaultRoleMember, list[0].Role)

	// both members are listed
	members, merr := db.Vaults().Members(ctx, owner, uid)
	must.NoError(t, merr)
	must.Len(t, 2, members)

	// member creates a document and a password
	docID, derr := db.Vaults().CreateDocument(ctx, &sitecontent.CreateVaultDocumentRequest{
		User:  member,
		Vault: uid,
		Label: "Bank",
		Slug:  "bank",
	})
	must.NoError(t, derr)
	must.Positive(t, docID)

	docs, lderr := db.Vaults().ListDocuments(ctx, &sitecontent.ListVaultDocumentsRequest{
		User:  member,
		Vault: uid,
	})
	must.NoError(t, lderr)
	must.Len(t, 1, docs)
	must.Eq(t, "Bank", docs[0].Label)
	must.False(t, docs[0].HasPasswords)

	vkCypher := encrypt.New(vk)
	ciphertext, cerr := vkCypher.Encrypt(conceal.New("hunter2"))
	must.NoError(t, cerr)
	pwID, perr := db.Vaults().CreatePassword(ctx, &sitecontent.CreateVaultPasswordRequest{
		User:      member,
		Vault:     uid,
		Document:  "bank",
		Encrypted: ciphertext,
	})
	must.NoError(t, perr)
	must.Positive(t, pwID)

	// the document now reports passwords, and the owner can decrypt them
	doc, gderr := db.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User:     owner,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, gderr)
	must.Len(t, 1, doc.Passwords)
	must.Eq(t, "hunter2", doc.Passwords[0].Unlock(vkCypher))

	// list passwords
	passwords, lperr := db.Vaults().ListPasswords(ctx, &sitecontent.ListVaultPasswordsRequest{
		User:     member,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, lperr)
	must.Len(t, 1, passwords)

	// update the password
	newCiphertext, cerr := vkCypher.Encrypt(conceal.New("correct-horse"))
	must.NoError(t, cerr)
	uperr := db.Vaults().UpdatePassword(ctx, &sitecontent.UpdateVaultPasswordRequest{
		ID:        pwID,
		User:      member,
		Vault:     uid,
		Document:  "bank",
		Encrypted: newCiphertext,
	})
	must.NoError(t, uperr)

	doc, gderr = db.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User:     member,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, gderr)
	must.Eq(t, "correct-horse", doc.Passwords[0].Unlock(vkCypher))

	// delete the password
	delerr := db.Vaults().DeletePassword(ctx, &sitecontent.DeleteVaultPasswordRequest{
		ID:       pwID,
		User:     member,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, delerr)

	doc, gderr = db.Vaults().GetDocument(ctx, &sitecontent.GetVaultDocumentRequest{
		User:     member,
		Vault:    uid,
		Document: "bank",
	})
	must.NoError(t, gderr)
	must.Len(t, 0, doc.Passwords)
}

func TestVaults_NonMemberDenied(t *testing.T) {
	t.Parallel()

	db, ctx := openTestDB(t)

	owner, ownerKey := insertPassphraseUser(t, ctx, db, "owner", "owner-passphrase-123")
	stranger, _ := insertPassphraseUser(t, ctx, db, "stranger", "stranger-passphrase-123")
	ownerCypher := encrypt.New(ownerKey)

	vk := encrypt.Key()
	ownerWrapped, werr := encrypt.Wrap(vk, ownerCypher)
	must.NoError(t, werr)

	uid := records.VaultsUnique(codes.New())
	cerr := db.Vaults().Create(ctx, &sitecontent.CreateVaultRequest{
		UID:        uid,
		Label:      "Family",
		Owner:      owner,
		WrappedKey: ownerWrapped,
	})
	must.NoError(t, cerr)

	// a non-member cannot get the vault
	_, gerr := db.Vaults().Get(ctx, stranger, uid)
	must.Error(t, gerr)

	// a non-member sees no documents
	docs, derr := db.Vaults().ListDocuments(ctx, &sitecontent.ListVaultDocumentsRequest{
		User:  stranger,
		Vault: uid,
	})
	must.NoError(t, derr)
	must.Len(t, 0, docs)

	// a non-member sees no members
	members, merr := db.Vaults().Members(ctx, stranger, uid)
	must.NoError(t, merr)
	must.Len(t, 0, members)
}
