// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package sitecontent

import (
	"errors"
	"time"

	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/go-conceal"
)

// CreateVaultRequest carries the values needed to create a new vault.
type CreateVaultRequest struct {
	UID        records.VaultsUnique
	Label      string
	Owner      users.Identity
	WrappedKey *conceal.Bytes // the vault key wrapped with the owner's personal key
}

func (r *CreateVaultRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if len(r.UID) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateName(r.Label) {
		return errors.New("label must contain at least one letter or number")
	}

	if r.Owner <= 0 {
		return errors.New("owner must be set")
	}

	if r.WrappedKey == nil || r.WrappedKey.IsZero() {
		return errors.New("vault key must be set")
	}

	return nil
}

// VaultListing describes a single vault on the list page.
type VaultListing struct {
	UID   records.VaultsUnique
	Label string
	Role  records.VaultRolesEnum
}

// Vault describes a single vault, including the caller's membership.
type Vault struct {
	UID          records.VaultsUnique
	Label        string
	Role         records.VaultRolesEnum
	WrappedKey   *conceal.Bytes // the caller's vault key, wrapped with their personal key
	Modification time.Time
}

// DeleteVaultRequest carries the values needed to delete a vault.
type DeleteVaultRequest struct {
	UID  records.VaultsUnique
	User users.Identity
}

func (r *DeleteVaultRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if len(r.UID) == 0 {
		return errors.New("vault must be set")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	return nil
}

// RemoveMemberRequest carries the values needed to remove a member from a vault.
type RemoveMemberRequest struct {
	Vault  records.VaultsUnique
	Owner  users.Identity
	Member users.Identity
}

func (r *RemoveMemberRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if r.Owner <= 0 {
		return errors.New("owner must be set")
	}

	if r.Member <= 0 {
		return errors.New("member must be set")
	}

	return nil
}

// InviteMemberRequest carries the values needed to invite a user to a vault.
type InviteMemberRequest struct {
	Vault      records.VaultsUnique
	Inviter    users.Identity
	Invitee    users.Identity
	Role       records.VaultRolesEnum
	WrappedKey *conceal.Bytes // the vault key wrapped with the server cypher
}

func (r *InviteMemberRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if r.Inviter <= 0 {
		return errors.New("inviter must be set")
	}

	if r.Invitee <= 0 {
		return errors.New("invitee must be set")
	}

	if r.Role != records.VaultRoleOwner && r.Role != records.VaultRoleMember {
		return errors.New("role must be owner or member")
	}

	if r.WrappedKey == nil || r.WrappedKey.IsZero() {
		return errors.New("vault key must be set")
	}

	return nil
}

// AcceptInvitationRequest carries the values needed to accept an invitation.
type AcceptInvitationRequest struct {
	Invitation records.VaultInvitationsAuto
	Invitee    users.Identity
	WrappedKey *conceal.Bytes // the vault key wrapped with the invitee's personal key
}

func (r *AcceptInvitationRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.Invitation <= 0 {
		return errors.New("invitation must be set")
	}

	if r.Invitee <= 0 {
		return errors.New("invitee must be set")
	}

	if r.WrappedKey == nil || r.WrappedKey.IsZero() {
		return errors.New("vault key must be set")
	}

	return nil
}

// VaultMember describes a member of a vault.
type VaultMember struct {
	Username string
	Role     records.VaultRolesEnum
}

// VaultInvitation describes a pending invitation to a vault.
type VaultInvitation struct {
	ID         records.VaultInvitationsAuto
	Vault      records.VaultsUnique
	Label      string
	Role       records.VaultRolesEnum
	WrappedKey *conceal.Bytes // the vault key wrapped with the server cypher
}

// CreateVaultDocumentRequest carries the values needed to create a document
// within a vault.
type CreateVaultDocumentRequest struct {
	User  users.Identity
	Vault records.VaultsUnique
	Label string
	Slug  string
}

func (r *CreateVaultDocumentRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateName(r.Label) {
		return errors.New("document must contain at least one letter or number")
	}

	if !ValidateSlug(r.Slug) {
		return errors.New("document must contain at least one letter or number")
	}

	return nil
}

// ListVaultDocumentsRequest carries the values needed to list a vault's
// documents.
type ListVaultDocumentsRequest struct {
	User  users.Identity
	Vault records.VaultsUnique
}

func (r *ListVaultDocumentsRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	return nil
}

// VaultDocumentListing describes a single document on a vault's document list.
type VaultDocumentListing struct {
	ID           records.VaultDocumentsAuto
	Label        string
	Slug         string
	HasPasswords bool
}

// GetVaultDocumentRequest carries the values needed to fetch a single vault
// document.
type GetVaultDocumentRequest struct {
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *GetVaultDocumentRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}

// DeleteVaultDocumentRequest carries the values needed to delete a document
// from a vault.
type DeleteVaultDocumentRequest struct {
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *DeleteVaultDocumentRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}

// VaultDocument describes a single vault document and its contents.
type VaultDocument struct {
	ID           records.VaultDocumentsAuto
	Label        string
	Slug         string
	Modification time.Time
	Passwords    []*VaultPassword
}

// VaultPassword is an encrypted password stored in a vault document.
type VaultPassword struct {
	ID records.VaultPasswordsAuto
	V  *conceal.Bytes
}

// Unlock decrypts the password value using the given cypher.
func (p *VaultPassword) Unlock(v encrypt.Cypher) string {
	return unlock(p.V, v)
}

// CreateVaultPasswordRequest carries the values needed to create a password in
// a vault document.
type CreateVaultPasswordRequest struct {
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Encrypted *conceal.Bytes
}

func (r *CreateVaultPasswordRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}

// GetVaultPasswordRequest carries the values needed to fetch a single password.
type GetVaultPasswordRequest struct {
	ID       records.VaultPasswordsAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *GetVaultPasswordRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.ID <= 0 {
		return errors.New("password must be set")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}

// ListVaultPasswordsRequest carries the values needed to list a document's
// passwords.
type ListVaultPasswordsRequest struct {
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *ListVaultPasswordsRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}

// UpdateVaultPasswordRequest carries the values needed to update a password.
type UpdateVaultPasswordRequest struct {
	ID        records.VaultPasswordsAuto
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Encrypted *conceal.Bytes
}

func (r *UpdateVaultPasswordRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.ID <= 0 {
		return errors.New("password must be set")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}

// DeleteVaultPasswordRequest carries the values needed to delete a password.
type DeleteVaultPasswordRequest struct {
	ID       records.VaultPasswordsAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *DeleteVaultPasswordRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if r.ID <= 0 {
		return errors.New("password must be set")
	}

	if r.User <= 0 {
		return errors.New("user must be set")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if !ValidateSlug(r.Document) {
		return errors.New("document must be set")
	}

	return nil
}
