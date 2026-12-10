// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package totp

import (
	"strings"
	"testing"
	"time"

	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

// RFC 6238 test vector, Appendix B: secret "12345678901234567890" (base32 of
// the ASCII string "12345678901234567890").
var rfcSecret = conceal.New("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ")

func TestCode_RFC6238Vectors(t *testing.T) {
	t.Parallel()

	vectors := []struct {
		when time.Time
		want string
	}{
		{time.Unix(59, 0), "94287082"}, // 8 digits in RFC, but we truncate to 6
		{time.Unix(1111111109, 0), "07081804"},
		{time.Unix(1111111111, 0), "14050471"},
		{time.Unix(1234567890, 0), "89005924"},
		{time.Unix(2000000000, 0), "69279037"},
	}

	for _, v := range vectors {
		got := Code(rfcSecret, v.when)
		// our implementation emits 6 digits; the RFC 6238 SHA1 test vectors are
		// 8 digits, so compare against the trailing 6 digits.
		must.Eq(t, v.want[len(v.want)-6:], got.Unveil())
	}
}

func TestCode_AlwaysSixDigits(t *testing.T) {
	t.Parallel()

	secret := Secret()

	for i := 0; i < 100; i++ {
		code := Code(secret, time.Unix(int64(i*7), 0))
		must.Eq(t, 6, code.Len())
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()

	secret := Secret()

	t.Run("matches current code", func(t *testing.T) {
		now := time.Unix(1_700_000_000, 0)
		code := Code(secret, now)
		must.True(t, Verify(secret, code, now))
	})

	t.Run("matches within window", func(t *testing.T) {
		now := time.Unix(1_700_000_000, 0)
		code := Code(secret, now)
		must.True(t, Verify(secret, code, now.Add(period*time.Second)))
		must.True(t, Verify(secret, code, now.Add(-period*time.Second)))
	})

	t.Run("rejects outside window", func(t *testing.T) {
		now := time.Unix(1_700_000_000, 0)
		code := Code(secret, now)
		must.False(t, Verify(secret, code, now.Add(2*period*time.Second)))
	})

	t.Run("rejects wrong code", func(t *testing.T) {
		now := time.Unix(1_700_000_000, 0)
		code := Code(secret, now)
		wrong := conceal.New("000000")
		if wrong.Equal(code) {
			wrong = conceal.New("000001")
		}
		must.False(t, Verify(secret, wrong, now))
	})

	t.Run("rejects malformed code", func(t *testing.T) {
		now := time.Unix(1_700_000_000, 0)
		must.False(t, Verify(secret, conceal.New("123"), now))
		must.False(t, Verify(secret, conceal.New("abcdef"), now))
		must.False(t, Verify(secret, conceal.New(""), now))
	})
}

func TestSecret_IsBase32(t *testing.T) {
	t.Parallel()

	secret := Secret()

	// 20 bytes -> 32 base32 (no padding) characters
	must.Eq(t, 32, secret.Len())
	must.False(t, strings.ContainsAny(secret.Unveil(), "="))
}

func TestURI(t *testing.T) {
	t.Parallel()

	uri := URI("alice", rfcSecret)
	must.StrHasPrefix(t, "otpauth://totp/OnlyLogins:alice?", uri)
	must.StrContains(t, uri, "secret="+rfcSecret.Unveil())
	must.StrContains(t, uri, "issuer=OnlyLogins")
	must.StrContains(t, uri, "digits=6")
	must.StrContains(t, uri, "period=30")
}
