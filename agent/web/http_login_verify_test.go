// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/ratelimit"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/pkg/tokens"
	"cattlecloud.net/onlylogins/pkg/totp"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/VictoriaMetrics/metrics"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

// testEnv returns a local-development runtime.Environment for tests.
func testEnv() runtime.Environment {
	return runtime.Setup(&runtime.Config{
		Domain:      "test.local",
		Environment: "local",
	})
}

// newLoginShared builds a fully populated loginShared for exercising the login
// and verification handlers.
func newLoginShared(store database.Store, pstore *tokens.Store[users.PendingLogin]) loggingIn {
	return loggingIn{
		log:         ulog.New("test"),
		store:       store,
		session:     mocks.NewSessions(),
		environment: testEnv(),
		metrics:     metrics.NewSet(),
		emails:      emails.New(metrics.NewSet(), emails.Null()),
		composer:    &messages.Composer{From: "no-reply@onlylogins.net", BaseURL: "https://onlylogins.net"},
		limiter:     ratelimit.New(ratelimit.WithLimit(33), ratelimit.WithWindow(time.Hour)),
		logins:      pstore,
	}
}

// enrollFactorUser creates a user and enrolls a single TOTP factor, returning
// the user identity, the derived key used to encrypt the secret, and the TOTP
// secret.
func enrollFactorUser(t *testing.T, store database.Store, username string) (users.Identity, *conceal.Bytes, *conceal.Text) {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	salt := encrypt.Salt()
	passphrase := conceal.New(testPassphrase)
	key := encrypt.DeriveKey(passphrase, salt)
	verifier := encrypt.MakeVerifier(key)

	id, err := store.Users().Create(ctx, &users.CreateUserRequest{
		Email:         username + "@example.com",
		Username:      username,
		Passphrase:    passphrase,
		Salt:          salt,
		Notifications: false,
	}, verifier)
	must.NoError(t, err)
	must.Positive(t, id)

	secret := totp.Secret()

	must.NoError(t, store.Factors(encrypt.New(key)).Add(ctx, id, "phone", secret))

	return id, key, secret
}

func TestLogin_WithFactor_RequiresVerification(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	enrollFactorUser(t, store, "alice")

	pstore := tokens.New[users.PendingLogin](time.Minute)
	h := &loginHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login.html"),
	}

	r := makeLoginRequest(t, url.Values{
		"username":   {"alice"},
		"passphrase": {testPassphrase},
	})
	r.RemoteAddr = "203.0.113.7:1234"

	w := httptest.NewRecorder()
	must.NoError(t, h.login(t.Context(), w, r))

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/login/verify", w.Header().Get("HX-Redirect"))

	var pendingCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == cookies.Pending {
			pendingCookie = c
		}
	}
	must.NotNil(t, pendingCookie)
	must.True(t, pendingCookie.HttpOnly)
	must.Positive(t, len(pendingCookie.Value))

	// the encryption and session cookies must not be issued yet
	for _, c := range w.Result().Cookies() {
		must.NotEq(t, cookies.Session, c.Name)
		must.NotEq(t, cookies.Encryption, c.Name)
	}
}

func TestLogin_WithoutFactor_Completes(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	salt := encrypt.Salt()
	passphrase := conceal.New(testPassphrase)
	key := encrypt.DeriveKey(passphrase, salt)
	verifier := encrypt.MakeVerifier(key)

	id, err := store.Users().Create(ctx, &users.CreateUserRequest{
		Email:         "bob@example.com",
		Username:      "bob",
		Passphrase:    passphrase,
		Salt:          salt,
		Notifications: false,
	}, verifier)
	must.NoError(t, err)
	must.Positive(t, id)

	pstore := tokens.New[users.PendingLogin](time.Minute)
	h := &loginHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login.html"),
	}

	r := makeLoginRequest(t, url.Values{
		"username":   {"bob"},
		"passphrase": {testPassphrase},
	})
	r.RemoteAddr = "203.0.113.7:1234"

	w := httptest.NewRecorder()
	must.NoError(t, h.login(t.Context(), w, r))

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/", w.Header().Get("HX-Redirect"))

	names := make(map[string]bool)
	for _, c := range w.Result().Cookies() {
		names[c.Name] = true
	}
	must.True(t, names[cookies.Session])
	must.True(t, names[cookies.Encryption])
}

func TestLoginVerify_GET_WithoutPendingRedirects(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	pstore := tokens.New[users.PendingLogin](time.Minute)

	h := &loginVerifyHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login_verify.html"),
	}

	r := requestGet(t, "/login/verify", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func TestLoginVerify_GET_FocusesCode(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	pstore := tokens.New[users.PendingLogin](time.Minute)
	token := pstore.Put(users.PendingLogin{ID: 1, Username: "alice"})

	h := &loginVerifyHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login_verify.html"),
	}

	r := requestGet(t, "/login/verify", &http.Cookie{Name: cookies.Pending, Value: token.Unveil()})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `id="code"`)
	must.StrContains(t, w.Body.String(), "autofocus")
}

func TestLoginVerify_Success(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id, key, secret := enrollFactorUser(t, store, "alice")

	pstore := tokens.New[users.PendingLogin](time.Minute)
	token := pstore.Put(users.PendingLogin{ID: id, Username: "alice", Key: key})

	h := &loginVerifyHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login_verify.html"),
	}

	code := totp.Code(secret, time.Now())

	r := requestPost(t, "/login/verify", &http.Cookie{Name: cookies.Pending, Value: token.Unveil()}, url.Values{
		"code": {code.Unveil()},
	})
	r.RemoteAddr = "203.0.113.7:1234"

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/", w.Header().Get("HX-Redirect"))

	names := make(map[string]bool)
	for _, c := range w.Result().Cookies() {
		names[c.Name] = true
	}
	must.True(t, names[cookies.Session])
	must.True(t, names[cookies.Encryption])
}

func TestLoginVerify_WrongCode(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id, key, secret := enrollFactorUser(t, store, "alice")

	pstore := tokens.New[users.PendingLogin](time.Minute)
	token := pstore.Put(users.PendingLogin{ID: id, Username: "alice", Key: key})

	h := &loginVerifyHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login_verify.html"),
	}

	wrong := conceal.New("000000")
	if totp.Verify(secret, wrong, time.Now()) {
		wrong = conceal.New("999999")
	}

	r := requestPost(t, "/login/verify", &http.Cookie{Name: cookies.Pending, Value: token.Unveil()}, url.Values{
		"code": {wrong.Unveil()},
	})
	r.RemoteAddr = "203.0.113.7:1234"

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "incorrect two-factor code")

	// no session or encryption cookie is issued on failure
	for _, c := range w.Result().Cookies() {
		must.NotEq(t, cookies.Session, c.Name)
		must.NotEq(t, cookies.Encryption, c.Name)
	}
}

func TestLoginVerify_ExpiredPending(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	pstore := tokens.New[users.PendingLogin](time.Minute)

	h := &loginVerifyHTTP{
		loggingIn: newLoginShared(store, pstore),
		html:      ui.Load("login_verify.html"),
	}

	r := requestPost(t, "/login/verify", &http.Cookie{Name: cookies.Pending, Value: "bogus"}, url.Values{
		"code": {"123456"},
	})
	r.RemoteAddr = "203.0.113.7:1234"

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), "expired")
}
