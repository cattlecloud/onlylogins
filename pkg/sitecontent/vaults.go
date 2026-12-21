// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package sitecontent

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"cattlecloud.net/go/webtools"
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

// RenameVaultRequest carries the values needed to rename a vault.
type RenameVaultRequest struct {
	Vault records.VaultsUnique
	Owner users.Identity
	Label string
}

func (r *RenameVaultRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}

	if len(r.Vault) == 0 {
		return errors.New("vault must be set")
	}

	if r.Owner <= 0 {
		return errors.New("owner must be set")
	}

	if !ValidateName(r.Label) {
		return errors.New("label must contain at least one letter or number")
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

	if r.Inviter == r.Invitee {
		return errors.New("cannot invite yourself")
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
	Username  string
	Email     string
	Role      records.VaultRolesEnum
	TwoFactor bool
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

	if r.Slug != Slugify(r.Label) {
		return errors.New("document slug must match label")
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
	HasWeblinks  bool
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

// RenameVaultDocumentRequest carries the values needed to rename a document in
// a vault.
type RenameVaultDocumentRequest struct {
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
	Label    string
	NewSlug  string
}

func (r *RenameVaultDocumentRequest) Validate() error {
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

	if !ValidateName(r.Label) {
		return errors.New("document must contain at least one letter or number")
	}

	if !ValidateSlug(r.NewSlug) {
		return errors.New("document must contain at least one letter or number")
	}

	if r.NewSlug != Slugify(r.Label) {
		return errors.New("document slug must match label")
	}

	return nil
}

// VaultDocument describes a single vault document and its contents.
type VaultDocument struct {
	ID           records.VaultDocumentsAuto
	Label        string
	Slug         string
	Modification time.Time
	Weblinks     []*VaultWeblink
	Usernames    []*VaultUsername
	Passwords    []*VaultPassword
	Keyvals      []*VaultKeyval
	Note         *VaultNote
}

// VaultWeblink is an encrypted website link stored in a vault document.
type VaultWeblink struct {
	ID records.VaultWeblinksAuto
	V  *conceal.Bytes
}

// Unlock decrypts the weblink value using the given cypher.
func (w *VaultWeblink) Unlock(v encrypt.Cypher) string {
	return unlock(w.V, v)
}

// VaultUsername is an encrypted username stored in a vault document.
type VaultUsername struct {
	ID records.VaultUsernamesAuto
	V  *conceal.Bytes
}

// Unlock decrypts the username value using the given cypher.
func (u *VaultUsername) Unlock(v encrypt.Cypher) string {
	return unlock(u.V, v)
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

// VaultKeyval is an encrypted key/value pair stored in a vault document.
type VaultKeyval struct {
	ID records.VaultKeyvalsAuto
	K  *conceal.Text
	V  *conceal.Bytes
}

// Unlock decrypts the key/value value using the given cypher.
func (k *VaultKeyval) Unlock(v encrypt.Cypher) string {
	return unlock(k.V, v)
}

// VaultNote is an encrypted note stored in a vault document.
type VaultNote struct {
	ID records.VaultNotesAuto
	V  *conceal.Bytes
}

// Unlock decrypts the note value using the given cypher.
func (n *VaultNote) Unlock(v encrypt.Cypher) string {
	return unlock(n.V, v)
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

// CreateVaultWeblinkRequest carries the values needed to create a weblink in a
// vault document.
type CreateVaultWeblinkRequest struct {
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	URL       string
	Encrypted *conceal.Bytes
}

func (r *CreateVaultWeblinkRequest) Validate() error {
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

	r.URL = strings.TrimSpace(r.URL)
	if r.URL == "" {
		return errors.New("url must be set")
	}
	if !strings.HasPrefix(r.URL, "http://") && !strings.HasPrefix(r.URL, "https://") {
		r.URL = "https://" + r.URL
	}

	r.URL = webtools.Sanitize(r.URL)

	return nil
}

// GetVaultWeblinkRequest carries the values needed to fetch a single weblink.
type GetVaultWeblinkRequest struct {
	ID       records.VaultWeblinksAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *GetVaultWeblinkRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("weblink must be set")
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

// ListVaultWeblinksRequest carries the values needed to list a document's
// weblinks.
type ListVaultWeblinksRequest struct {
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *ListVaultWeblinksRequest) Validate() error {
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

// UpdateVaultWeblinkRequest carries the values needed to update a weblink.
type UpdateVaultWeblinkRequest struct {
	ID        records.VaultWeblinksAuto
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	URL       string
	Encrypted *conceal.Bytes
}

func (r *UpdateVaultWeblinkRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("weblink must be set")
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

	r.URL = strings.TrimSpace(r.URL)
	if r.URL == "" {
		return errors.New("url must be set")
	}
	if !strings.HasPrefix(r.URL, "http://") && !strings.HasPrefix(r.URL, "https://") {
		r.URL = "https://" + r.URL
	}

	r.URL = webtools.Sanitize(r.URL)

	return nil
}

// DeleteVaultWeblinkRequest carries the values needed to delete a weblink.
type DeleteVaultWeblinkRequest struct {
	ID       records.VaultWeblinksAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *DeleteVaultWeblinkRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("weblink must be set")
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

// CreateVaultUsernameRequest carries the values needed to create a username in
// a vault document.
type CreateVaultUsernameRequest struct {
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Username  string
	Encrypted *conceal.Bytes
}

func (r *CreateVaultUsernameRequest) Validate() error {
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

	r.Username = strings.TrimSpace(r.Username)
	if r.Username == "" {
		return errors.New("username must be set")
	}
	if len(r.Username) > maxUsernameLength {
		return fmt.Errorf("username must not exceed %d characters", maxUsernameLength)
	}

	return nil
}

// GetVaultUsernameRequest carries the values needed to fetch a single username.
type GetVaultUsernameRequest struct {
	ID       records.VaultUsernamesAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *GetVaultUsernameRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("username must be set")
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

// UpdateVaultUsernameRequest carries the values needed to update a username.
type UpdateVaultUsernameRequest struct {
	ID        records.VaultUsernamesAuto
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Username  string
	Encrypted *conceal.Bytes
}

func (r *UpdateVaultUsernameRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("username must be set")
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

	r.Username = strings.TrimSpace(r.Username)
	if r.Username == "" {
		return errors.New("username must be set")
	}
	if len(r.Username) > maxUsernameLength {
		return fmt.Errorf("username must not exceed %d characters", maxUsernameLength)
	}

	return nil
}

// DeleteVaultUsernameRequest carries the values needed to delete a username.
type DeleteVaultUsernameRequest struct {
	ID       records.VaultUsernamesAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *DeleteVaultUsernameRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("username must be set")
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

// CreateVaultKeyvalRequest carries the values needed to create a key/value pair
// in a vault document.
type CreateVaultKeyvalRequest struct {
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Key       string
	Encrypted *conceal.Bytes
}

func (r *CreateVaultKeyvalRequest) Validate() error {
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

	r.Key = strings.TrimSpace(r.Key)
	if r.Key == "" {
		return errors.New("key must be set")
	}
	if len(r.Key) > maxKeyLength {
		return fmt.Errorf("key must not exceed %d characters", maxKeyLength)
	}

	return nil
}

// GetVaultKeyvalRequest carries the values needed to fetch a single key/value
// pair.
type GetVaultKeyvalRequest struct {
	ID       records.VaultKeyvalsAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *GetVaultKeyvalRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("key value must be set")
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

// UpdateVaultKeyvalRequest carries the values needed to update a key/value
// pair.
type UpdateVaultKeyvalRequest struct {
	ID        records.VaultKeyvalsAuto
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Key       string
	Encrypted *conceal.Bytes
}

func (r *UpdateVaultKeyvalRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("key value must be set")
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

	r.Key = strings.TrimSpace(r.Key)
	if r.Key == "" {
		return errors.New("key must be set")
	}
	if len(r.Key) > maxKeyLength {
		return fmt.Errorf("key must not exceed %d characters", maxKeyLength)
	}

	return nil
}

// DeleteVaultKeyvalRequest carries the values needed to delete a key/value
// pair.
type DeleteVaultKeyvalRequest struct {
	ID       records.VaultKeyvalsAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *DeleteVaultKeyvalRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("key value must be set")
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

// CreateVaultNoteRequest carries the values needed to create a note in a vault
// document.
type CreateVaultNoteRequest struct {
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Encrypted *conceal.Bytes
}

func (r *CreateVaultNoteRequest) Validate() error {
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

// GetVaultNoteRequest carries the values needed to fetch a document's note.
type GetVaultNoteRequest struct {
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *GetVaultNoteRequest) Validate() error {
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

// UpdateVaultNoteRequest carries the values needed to update a note.
type UpdateVaultNoteRequest struct {
	ID        records.VaultNotesAuto
	User      users.Identity
	Vault     records.VaultsUnique
	Document  string
	Encrypted *conceal.Bytes
}

func (r *UpdateVaultNoteRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("note must be set")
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

// DeleteVaultNoteRequest carries the values needed to delete a note.
type DeleteVaultNoteRequest struct {
	ID       records.VaultNotesAuto
	User     users.Identity
	Vault    records.VaultsUnique
	Document string
}

func (r *DeleteVaultNoteRequest) Validate() error {
	if r == nil {
		return errors.New("must not be nil")
	}
	if r.ID <= 0 {
		return errors.New("note must be set")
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
