// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package encrypt

import (
	"errors"
	"regexp"

	"cattlecloud.net/onlylogins/pkg/entropy"
)

// vaultPassphraseRe matches a uuid-shaped passphrase (version bits ignored)
var vaultPassphraseRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// minVaultEntropyBits is the Shannon entropy floor for the vault passphrase
//
// A uniformly random uuid is expected to measure at least ~104 bits with the
// entropy package; 100 bits rejects degenerate values (e.g. "0000-...")"
const minVaultEntropyBits = 100.0

// Config is the configuration for the server-wide Cypher used to encrypt
// features whose ciphertext is meant to be readable by anyone (e.g. share
// links received by a third party).
//
// The Passphrase is fed through Argon2id (with a fixed domain-separation salt)
// to derive the 32-byte AES-GCM key stored in the Cypher.
type Config struct {
	// Passphrase is the plaintext passphrase, suitable only for local
	// development. It is mutually exclusive with Sealed.
	Passphrase string `toml:"passphrase"`

	// Sealed is the path to a passphrase sealed to a TPM. It is mutually
	// exclusive with Passphrase and required in production.
	Sealed string `toml:"sealed"`

	// Device is the path to the TPM device used to unseal the passphrase.
	// It is required when Sealed is set.
	Device string `toml:"device"`
}

// ValidatePassphrase reports whether passphrase is a suitable vault passphrase.
//
// The passphrase must have the quasi-uuid4 shape and must carry at least
// minVaultEntropyBits of Shannon entropy.
func ValidatePassphrase(passphrase string) error {
	if !vaultPassphraseRe.MatchString(passphrase) {
		return errors.New("vault passphrase must be in quasi-uuid4 format")
	}

	if entropy.Bits(passphrase) < minVaultEntropyBits {
		return errors.New("vault passphrase is not random enough")
	}

	return nil
}

func (c *Config) Validate() error {
	switch {
	case c == nil:
		return errors.New("vault config must be set")
	case c.Passphrase != "" && c.Sealed != "":
		return errors.New("vault passphrase and sealed are mutually exclusive")
	case c.Passphrase == "" && c.Sealed == "":
		return errors.New("vault passphrase or sealed must be set")
	case c.Passphrase != "":
		return ValidatePassphrase(c.Passphrase)
	case c.Passphrase == "" && c.Device == "":
		return errors.New("vault device must be set when sealed is set")
	default:
		return nil
	}
}
