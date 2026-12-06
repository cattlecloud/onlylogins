// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package sitecontent

import (
	"testing"

	"github.com/shoenig/test/must"
)

func TestCreateVaultWeblinkRequest_Validate(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		r    *CreateVaultWeblinkRequest
	}{
		{"missing user", &CreateVaultWeblinkRequest{Vault: "vault-uid", Document: "d", URL: "https://example.com"}},
		{"missing vault", &CreateVaultWeblinkRequest{User: 1, Document: "d", URL: "https://example.com"}},
		{"missing document", &CreateVaultWeblinkRequest{User: 1, Vault: "vault-uid", URL: "https://example.com"}},
		{"missing url", &CreateVaultWeblinkRequest{User: 1, Vault: "vault-uid", Document: "d"}},
	} {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			err := tc.r.Validate()
			must.Error(t, err)
		})
	}

	t.Run("scheme is added", func(t *testing.T) {
		r := &CreateVaultWeblinkRequest{User: 1, Vault: "vault-uid", Document: "d", URL: "example.com"}
		err := r.Validate()
		must.NoError(t, err)
		must.Eq(t, "https://example.com", r.URL)
	})

	t.Run("tracker parameters are removed", func(t *testing.T) {
		r := &CreateVaultWeblinkRequest{User: 1, Vault: "vault-uid", Document: "d", URL: "https://example.com?utm_source=abc&file=AA"}
		err := r.Validate()
		must.NoError(t, err)
		must.Eq(t, "https://example.com?file=AA", r.URL)
	})

	t.Run("scheme is added before trackers are removed", func(t *testing.T) {
		r := &CreateVaultWeblinkRequest{User: 1, Vault: "vault-uid", Document: "d", URL: "example.com?utm_source=abc"}
		err := r.Validate()
		must.NoError(t, err)
		must.Eq(t, "https://example.com", r.URL)
	})
}

func TestUpdateVaultWeblinkRequest_Validate(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		r    *UpdateVaultWeblinkRequest
	}{
		{"missing id", &UpdateVaultWeblinkRequest{User: 1, Vault: "vault-uid", Document: "d", URL: "https://example.com"}},
		{"missing user", &UpdateVaultWeblinkRequest{ID: 1, Vault: "vault-uid", Document: "d", URL: "https://example.com"}},
		{"missing vault", &UpdateVaultWeblinkRequest{ID: 1, User: 1, Document: "d", URL: "https://example.com"}},
		{"missing document", &UpdateVaultWeblinkRequest{ID: 1, User: 1, Vault: "vault-uid", URL: "https://example.com"}},
		{"missing url", &UpdateVaultWeblinkRequest{ID: 1, User: 1, Vault: "vault-uid", Document: "d"}},
	} {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			err := tc.r.Validate()
			must.Error(t, err)
		})
	}

	t.Run("tracker parameters are removed", func(t *testing.T) {
		r := &UpdateVaultWeblinkRequest{ID: 1, User: 1, Vault: "vault-uid", Document: "d", URL: "https://example.com?gclid=abc"}
		err := r.Validate()
		must.NoError(t, err)
		must.Eq(t, "https://example.com", r.URL)
	})
}
