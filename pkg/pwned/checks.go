// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package pwned

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/httpclient"
	"cattlecloud.net/onlylogins/pkg/version"
	"github.com/shoenig/go-conceal"
)

const (
	defaultBaseURL = "https://api.pwnedpasswords.com/range/"
	maxBodySize    = 1 << 20 // 1 MiB
	requestTimeout = 2 * time.Second
)

type Checker interface {
	Check(*conceal.Text) bool
}

type checker struct {
	client  *http.Client
	log     *ulog.Log
	baseURL string
}

func New() Checker {
	return &checker{
		client:  httpclient.Get(),
		baseURL: defaultBaseURL,
		log:     ulog.New("pwned"),
	}
}

// Check reports whether secret is known to have appeared in a previous data
// breach according to the Have I Been Pwned Passwords API. Only the
// first five characters of the secret's SHA-1 hash are sent to the API.
//
// An error is treated as not compromised (fail open).
func (c *checker) Check(secret *conceal.Text) bool {
	if secret.IsZero() {
		return false
	}

	sum := sha1.Sum([]byte(secret.Unveil()))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := hash[:5], hash[5:]

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+prefix, nil)
	if err != nil {
		c.log.W.Fmt("unable to create pwned password request: %v", err)
		return false
	}
	req.Header.Set("User-Agent", version.UserAgent())
	req.Header.Set("Add-Padding", "true")

	resp, err := c.client.Do(req)
	if err != nil {
		c.log.W.Fmt("unable to query pwned password api: %v", err)
		return false
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		c.log.W.Fmt("unexpected status from pwned password api: %d", resp.StatusCode)
		return false
	}

	return c.matches(io.LimitReader(resp.Body, maxBodySize), suffix)
}

func (c *checker) matches(r io.Reader, suffix string) bool {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		lineSuffix, countStr, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(lineSuffix, suffix) {
			continue
		}
		count, err := strconv.ParseUint(strings.TrimSpace(countStr), 10, 64)
		if err != nil {
			c.log.W.Fmt("unable to parse pwned password api response: %v", err)
			return false
		}
		return count > 0
	}
	if err := scanner.Err(); err != nil {
		c.log.W.Fmt("unable to read pwned password api response: %v", err)
	}
	return false
}
