// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// Package totp implements the time-based one-time password (TOTP) algorithm
// described by RFC 6238, used for enrolling authenticator applications as a
// second factor.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shoenig/go-conceal"
)

const (
	// issuer is the human-readable service name embedded in otpauth URIs.
	issuer = "OnlyLogins"

	// digits is the number of digits in a TOTP code.
	digits = 6

	// period is the length, in seconds, of each time step.
	period = 30

	// window is the number of steps on either side of the current one accepted
	// during verification, to tolerate minor clock skew.
	window = 1
)

// Secret returns a new random TOTP secret encoded as base32 without padding.
//
// The secret is 160 random bits, the size recommended by RFC 4226.
func Secret() *conceal.Text {
	b := make([]byte, 20)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		panic("totp: unable to read from crypto/rand")
	}
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	return conceal.New(s)
}

// URI builds an otpauth:// URI used to enroll account into an authenticator
// application with the given secret.
func URI(account string, secret *conceal.Text) string {
	params := url.Values{}
	params.Set("secret", secret.Unveil())
	params.Set("issuer", issuer)
	params.Set("algorithm", "SHA1")
	params.Set("digits", strconv.Itoa(digits))
	params.Set("period", strconv.Itoa(period))

	return "otpauth://totp/" + issuer + ":" + url.PathEscape(account) + "?" + params.Encode()
}

// Code computes the TOTP code for secret at the given time.
func Code(secret *conceal.Text, now time.Time) *conceal.Text {
	return codeAt(secret, uint64(now.Unix()/period))
}

// Verify reports whether code is valid for secret at time now, accepting a
// window of one period on either side of the current one.
func Verify(secret, code *conceal.Text, now time.Time) bool {
	counter := uint64(now.Unix() / period)

	for step := -window; step <= window; step++ {
		want := codeAt(secret, counter+uint64(step))
		if want.Equal(code) {
			return true
		}
	}

	return false
}

// codeAt computes the RFC 6238 code for secret at the given time counter. It
// returns the empty string when the secret cannot be decoded.
func codeAt(secret *conceal.Text, counter uint64) *conceal.Text {
	clean := strings.TrimSpace(secret.Unveil())
	upper := strings.ToUpper(clean)

	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(upper)
	if err != nil {
		return conceal.New("")
	}

	msg := make([]byte, 8)
	binary.BigEndian.PutUint64(msg, counter)

	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg)
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	truncated := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	s := fmt.Sprintf("%06d", truncated%1_000_000)
	return conceal.New(s)
}
