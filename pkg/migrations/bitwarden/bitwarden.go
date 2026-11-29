// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package bitwarden

import "time"

// Export is the root of an unencrypted Bitwarden vault export.
type Export struct {
	Encrypted bool     `json:"encrypted"`
	Folders   []Folder `json:"folders"`
	Items     []Item   `json:"items"`
}

type Folder struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// Item is a single vault entry. Type indicates what this item is.
//
//	1 = Login, 2 = Secure Note, 3 = Card, 4 = Identity.
type Item struct {
	Type            int               `json:"type"`
	Favorite        bool              `json:"favorite"`
	Reprompt        int               `json:"reprompt"`
	ID              string            `json:"id"`
	CollectionIDs   []string          `json:"collectionIds"`
	FolderID        string            `json:"folderId,omitempty"`
	Name            string            `json:"name"`
	Notes           string            `json:"notes,omitempty"`
	Fields          []Field           `json:"fields"`
	Login           *Login            `json:"login,omitempty"`
	SecureNote      *SecureNote       `json:"secureNote,omitempty"`
	PasswordHistory []PasswordHistory `json:"passwordHistory"`
	CreationDate    time.Time         `json:"creationDate"`
	RevisionDate    time.Time         `json:"revisionDate"`
}

type Login struct {
	URIs             []URI             `json:"uris"`
	Fido2Credentials []Fido2Credential `json:"fido2Credentials"`
	Username         string            `json:"username,omitempty"`
	Password         string            `json:"password,omitempty"`
	TOTP             string            `json:"totp,omitempty"`
}

type URI struct {
	URI   string `json:"uri"`
	Match *int   `json:"match,omitempty"`
}

type Fido2Credential struct {
	CredentialID    string    `json:"credentialId"`
	KeyType         string    `json:"keyType"`
	KeyAlgorithm    string    `json:"keyAlgorithm"`
	KeyCurve        string    `json:"keyCurve"`
	KeyValue        string    `json:"keyValue"`
	RPID            string    `json:"rpId"`
	UserHandle      string    `json:"userHandle"`
	UserName        string    `json:"userName"`
	Counter         uint32    `json:"counter"`
	RPName          string    `json:"rpName"`
	UserDisplayName string    `json:"userDisplayName"`
	Discoverable    string    `json:"discoverable"`
	CreationDate    time.Time `json:"creationDate"`
}

// Field is a custom item field.
//
// Type: 0 = text, 1 = hidden, 2 = boolean, 3 = linked
type Field struct {
	Type  int    `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SecureNote.
//
// Type: 0 = generic note.
type SecureNote struct {
	Type int `json:"type"`
}

type PasswordHistory struct {
	Password     string    `json:"password"`
	LastUsedDate time.Time `json:"lastUsedDate"`
}
