// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package database

import (
	"testing"

	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/pkg/codes"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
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
