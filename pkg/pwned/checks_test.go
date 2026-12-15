// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package pwned

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"cattlecloud.net/go/ulog"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

// SHA-1("password") = 5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8
const (
	testPrefix = "5BAA6"
	testSuffix = "1E4C9B93F3F0682250B6CF8331B7EE68FD8"
)

func newTestChecker(t *testing.T, handler http.HandlerFunc) *checker {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &checker{
		client:  srv.Client(),
		baseURL: srv.URL + "/range/",
		log:     ulog.New("pwned-test"),
	}
}

func TestCheck_Leaked(t *testing.T) {
	t.Parallel()

	var gotPath, gotUA, gotPadding string
	c := newTestChecker(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUA = r.Header.Get("User-Agent")
		gotPadding = r.Header.Get("Add-Padding")
		_, _ = w.Write([]byte("0018A45C4D1DEF81644B54AB7F969B88D65:1\r\n" +
			testSuffix + ":42\r\n"))
	})

	must.True(t, c.Check(conceal.New("password")))
	must.Eq(t, "/range/"+testPrefix, gotPath)
	must.Eq(t, "true", gotPadding)
	must.StrHasPrefix(t, "ONLYLOGINS/dirty", gotUA)
}

func TestCheck_PaddingZeroCount(t *testing.T) {
	t.Parallel()

	c := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testSuffix + ":0\r\n"))
	})
	must.False(t, c.Check(conceal.New("password")))
}

func TestCheck_NotFound(t *testing.T) {
	t.Parallel()

	c := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("0018A45C4D1DEF81644B54AB7F969B88D65:1\r\n"))
	})
	must.False(t, c.Check(conceal.New("password")))
}

func TestCheck_StatusError(t *testing.T) {
	t.Parallel()

	c := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	must.False(t, c.Check(conceal.New("password")))
}

func TestCheck_MalformedResponse(t *testing.T) {
	t.Parallel()

	c := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testSuffix + ":not-a-number\r\n"))
	})
	must.False(t, c.Check(conceal.New("password")))
}

func TestCheck_ConnectionError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close()
	c := &checker{
		client:  srv.Client(),
		baseURL: srv.URL + "/range/",
		log:     ulog.New("pwned-test"),
	}

	must.False(t, c.Check(conceal.New("password")))
}

func TestCheck_EmptySecret(t *testing.T) {
	t.Parallel()

	called := false
	c := newTestChecker(t, func(http.ResponseWriter, *http.Request) {
		called = true
	})

	must.False(t, c.Check(nil))
	must.False(t, c.Check(conceal.New("")))
	must.False(t, called)
}
