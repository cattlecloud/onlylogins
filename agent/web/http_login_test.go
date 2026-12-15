// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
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
	"cattlecloud.net/onlylogins/pkg/pwned"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/VictoriaMetrics/metrics"
	"github.com/gorilla/mux"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
	"oss.indeed.com/go/libemail"
)

// testPassphrase is a passphrase that satisfies every validation rule and is
// not on the forbidden list, so it can stand in for a real signup credential.
const testPassphrase = "purple monkey dishwasher 42 bingo"

func makeLoginRequest(t *testing.T, values url.Values) *http.Request {
	t.Helper()

	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "/login?do=create", nil)
	must.NoError(t, err)

	r.PostForm = values
	return r
}

type stubPwned struct {
	mu      sync.Mutex
	leaked  bool
	checked []string
}

func (s *stubPwned) Check(secret *conceal.Text) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checked = append(s.checked, secret.Unveil())
	return s.leaked
}

func (s *stubPwned) checkedSecrets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.checked...)
}

func newStubPwned(leaked bool) *stubPwned {
	return &stubPwned{leaked: leaked}
}

func newSignupRouter(t *testing.T) (*mux.Router, database.Store) {
	t.Helper()
	return newSignupRouterChecks(t, newStubPwned(false))
}

// newSignupRouterChecks builds a mux router with a /login endpoint backed
// by an in-memory store; consistent with the per-test setup used elsewhere.
func newSignupRouterChecks(t *testing.T, checker pwned.Checker) (*mux.Router, database.Store) {
	t.Helper()

	env := runtime.Setup(&runtime.Config{
		Domain:      "test.local",
		Environment: "local",
	})

	store := mockdb.Open(t)

	// pre-load authorize table by inserting one user so unique-constraint
	// conditions can be exercised; not required at this point
	routes := mux.NewRouter()
	routes.Handle("/login", &loginHTTP{
		log:         ulog.New("test"),
		store:       store,
		session:     mocks.NewSessions(),
		environment: env,
		html:        ui.Load("login.html"),
		metrics:     metrics.NewSet(),
		limiter:     ratelimit.New(ratelimit.WithLimit(33), ratelimit.WithWindow(time.Hour)),
		pwned:       checker,
	})

	return routes, store
}

// The login form is the one place the browser is meant to hold a credential:
// the master passphrase for the onlylogins account. Marking the fields
// explicitly keeps the browser (and other password managers) focused on
// this one credential.
func TestLoginPage_CredentialAutocomplete(t *testing.T) {
	t.Parallel()

	routes, _ := newSignupRouter(t)

	r := requestGet(t, "/login", nil)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `autocomplete="username"`)
	must.StrContains(t, body, `autocomplete="current-password"`)
	must.StrContains(t, body, `autocomplete="new-password"`)
}

func TestSignupFields(t *testing.T) {
	t.Parallel()

	t.Run("all fields present", func(t *testing.T) {
		request := makeLoginRequest(t, url.Values{
			"signup-email":      {"you@example.com"},
			"signup-username":   {"alice"},
			"signup-passphrase": {testPassphrase},
			"signup-confirm":    {testPassphrase},
			"notifications":     {"true"},
			"marketing":         {"true"},
		})

		got := (&loginHTTP{}).signupFields(request)

		must.Eq(t, "you@example.com", got.Email)
		must.Eq(t, "alice", got.Username)
		must.Eq(t, testPassphrase, got.Passphrase.Unveil())
		must.Eq(t, testPassphrase, got.Confirm.Unveil())
		must.True(t, got.Notifications)
		must.True(t, got.Marketing)
		must.Nil(t, got.Salt)
	})

	t.Run("checkboxes unchecked", func(t *testing.T) {
		request := makeLoginRequest(t, url.Values{
			"signup-email":      {"you@example.com"},
			"signup-username":   {"alice"},
			"signup-passphrase": {testPassphrase},
			"signup-confirm":    {testPassphrase},
		})

		got := (&loginHTTP{}).signupFields(request)

		must.False(t, got.Notifications)
		must.False(t, got.Marketing)
		must.Eq(t, testPassphrase, got.Confirm.Unveil())
	})

	t.Run("missing required field", func(t *testing.T) {
		request := makeLoginRequest(t, url.Values{
			"signup-username":   {"alice"},
			"signup-passphrase": {testPassphrase},
		})

		must.Panic(t, func() {
			(&loginHTTP{}).signupFields(request)
		})
	})

	t.Run("checkbox on", func(t *testing.T) {
		request := makeLoginRequest(t, url.Values{
			"signup-email":      {"you@example.com"},
			"signup-username":   {"alice"},
			"signup-passphrase": {testPassphrase},
			"signup-confirm":    {testPassphrase},
			"notifications":     {"on"},
			"marketing":         {"on"},
		})

		got := (&loginHTTP{}).signupFields(request)

		must.True(t, got.Notifications)
		must.True(t, got.Marketing)
	})

	t.Run("extra fields ignored", func(t *testing.T) {
		request := makeLoginRequest(t, url.Values{
			"signup-email":       {"you@example.com"},
			"signup-username":    {"alice"},
			"signup-passphrase":  {testPassphrase},
			"signup-confirm":     {testPassphrase},
			"not-used-elsewhere": {"true"},
			"no-recovery":        {"true"},
		})

		got := (&loginHTTP{}).signupFields(request)

		must.Eq(t, "you@example.com", got.Email)
		must.Eq(t, "alice", got.Username)
		must.Eq(t, testPassphrase, got.Passphrase.Unveil())
	})
}

func TestSignup_NewUser_Redirects(t *testing.T) {
	t.Parallel()

	routes, _ := newSignupRouter(t)

	r := makeLoginRequest(t, url.Values{
		"signup-email":      {"alice@example.com"},
		"signup-username":   {"alice"},
		"signup-passphrase": {testPassphrase},
		"signup-confirm":    {testPassphrase},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	// htmx.SetRedirect writes StatusFound along with the Hx-Redirect header
	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/", w.Header().Get("Hx-Redirect"))
}

func TestSignup_DuplicateUsername_RendersNiceError(t *testing.T) {
	t.Parallel()

	routes, _ := newSignupRouter(t)

	// first signup succeeds and creates the row
	r1 := makeLoginRequest(t, url.Values{
		"signup-email":      {"alice@example.com"},
		"signup-username":   {"alice"},
		"signup-passphrase": {testPassphrase},
		"signup-confirm":    {testPassphrase},
	})
	w1 := httptest.NewRecorder()
	routes.ServeHTTP(w1, r1)
	must.Eq(t, http.StatusFound, w1.Code)
	must.Eq(t, "/", w1.Header().Get("Hx-Redirect"))

	// second signup with the same username should fail with the friendly
	// ErrUsernameTaken message
	r2 := makeLoginRequest(t, url.Values{
		"signup-email":      {"someone-else@example.com"},
		"signup-username":   {"alice"},
		"signup-passphrase": {"different passphrase but long enough"},
		"signup-confirm":    {"different passphrase but long enough"},
	})
	w2 := httptest.NewRecorder()
	routes.ServeHTTP(w2, r2)

	must.Eq(t, http.StatusOK, w2.Code)
	body := w2.Body.String()
	must.StrContains(t, body, `<span id="error" hx-swap-oob="true">`)
	must.StrContains(t, body, database.ErrUsernameTaken.Error())
	// must not leak any underlying sqlite / litesql error text
	must.StrNotContains(t, body, "litesql")
}

func TestSignup_InvalidEmail_RendersValidationError(t *testing.T) {
	t.Parallel()

	routes, _ := newSignupRouter(t)

	r := makeLoginRequest(t, url.Values{
		"signup-email":      {"not-an-email"},
		"signup-username":   {"alice"},
		"signup-passphrase": {testPassphrase},
		"signup-confirm":    {testPassphrase},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `<span id="error" hx-swap-oob="true">`)
	must.StrNotContains(t, body, database.ErrUsernameTaken.Error())
}

func TestSignup_LeakedPassphrase_RendersError(t *testing.T) {
	t.Parallel()

	checker := newStubPwned(true)
	routes, store := newSignupRouterChecks(t, checker)

	r := makeLoginRequest(t, url.Values{
		"signup-email":      {"alice@example.com"},
		"signup-username":   {"alice"},
		"signup-passphrase": {testPassphrase},
		"signup-confirm":    {testPassphrase},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `<span id="error" hx-swap-oob="true">`)
	must.StrContains(t, body, ErrPassphraseLeak.Error())

	// no user was created
	const baseline = 1 // mockdb seeds a baseline _nobody user
	count, cerr := store.Users().Count(t.Context())
	must.NoError(t, cerr)
	must.Eq(t, baseline, count)

	must.Eq(t, []string{testPassphrase}, checker.checkedSecrets())
}

func TestSignup_InvalidFields_SkipsLeakCheck(t *testing.T) {
	t.Parallel()

	checker := newStubPwned(true)
	routes, _ := newSignupRouterChecks(t, checker)

	r := makeLoginRequest(t, url.Values{
		"signup-email":      {"not-an-email"},
		"signup-username":   {"alice"},
		"signup-passphrase": {testPassphrase},
		"signup-confirm":    {testPassphrase},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="error" hx-swap-oob="true">`)
	must.Len(t, 0, checker.checkedSecrets())
}

func TestSignup_MismatchedPassphrases_ReturnsError(t *testing.T) {
	t.Parallel()

	routes, store := newSignupRouter(t)

	r := makeLoginRequest(t, url.Values{
		"signup-email":      {"alice@example.com"},
		"signup-username":   {"alice"},
		"signup-passphrase": {testPassphrase},
		"signup-confirm":    {"completely different but still long enough"},
	})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `<span id="error" hx-swap-oob="true">`)
	must.StrContains(t, body, "passphrases do not match")

	// server-side defense: no user was created even though the request
	// looked otherwise valid (both values met length constraints).
	// mockdb seeds a baseline `_nobody` user on init, so the baseline
	// count is 1; a new signup would push it to 2.
	const baseline = 1
	count, cerr := store.Users().Count(t.Context())
	must.NoError(t, cerr)
	must.Eq(t, baseline, count)
}

func TestLogin_RateLimited(t *testing.T) {
	t.Parallel()

	const ip = "203.0.113.7"

	// exhaust the single allowed attempt so the next one is rejected
	limiter := ratelimit.New(ratelimit.WithLimit(1), ratelimit.WithWindow(time.Hour))
	must.True(t, limiter.Allow(ip))

	metset := metrics.NewSet()
	h := &loginHTTP{
		log:     ulog.New("test"),
		metrics: metset,
		limiter: limiter,
	}

	r := makeLoginRequest(t, url.Values{
		"username":   {"alice"},
		"passphrase": {testPassphrase},
	})
	r.RemoteAddr = ip + ":1234"

	w := httptest.NewRecorder()
	err := h.login(t.Context(), w, r)
	must.NoError(t, err)

	// the generic message is rendered and reveals nothing about the account
	body := w.Body.String()
	must.StrContains(t, body, ErrManyAttempts.Error())
	must.StrNotContains(t, body, database.ErrIncorrectCredentials.Error())

	// the rejection is counted
	must.Eq(t, uint64(1), metset.GetOrCreateCounter("ol_logins_limited_total").Get())
}

// recordingSender captures every message it is asked to send.
type recordingSender struct {
	sent chan libemail.Message
}

func (r *recordingSender) Send(m libemail.Message) error {
	r.sent <- m
	return nil
}

func TestLoginHTTP_email_NotificationsEnabled(t *testing.T) {
	t.Parallel()

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	ctx, cancel := scope.WithCancel(t.Context())
	defer cancel()
	q.Start(ctx)

	h := &loginHTTP{
		emails: q,
		composer: &messages.Composer{
			From:    "no-reply@onlylogins.net",
			BaseURL: "https://onlylogins.net",
		},
	}

	h.email(&users.CreateUserRequest{
		Email:         "alice@example.com",
		Notifications: true,
	})

	select {
	case m := <-sent:
		must.Eq(t, []string{"alice@example.com"}, m.Recipients())
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the welcome email")
	}
}

func TestLoginHTTP_email_NotificationsDisabled(t *testing.T) {
	t.Parallel()

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	h := &loginHTTP{
		emails: q,
		composer: &messages.Composer{
			From:    "no-reply@onlylogins.net",
			BaseURL: "https://onlylogins.net",
		},
	}

	h.email(&users.CreateUserRequest{
		Email:         "alice@example.com",
		Notifications: false,
	})

	must.Eq(t, 0, len(sent))
}

// newDeviceTestUser inserts a user with the given security-notification
// preference and returns its identity.
func newDeviceTestUser(t *testing.T, store database.Store, notifications bool) users.Identity {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	salt := encrypt.Salt()
	passphrase := conceal.New("pass+alice long enough")
	key := encrypt.DeriveKey(passphrase, salt)
	verifier := encrypt.MakeVerifier(key)

	id, err := store.Users().Create(ctx, &users.CreateUserRequest{
		Email:         "alice@example.com",
		Username:      "alice",
		Passphrase:    passphrase,
		Salt:          salt,
		Notifications: notifications,
	}, verifier)
	must.NoError(t, err)
	must.Positive(t, id)
	return id
}

func TestLoginHTTP_newDeviceEmail_NotificationsEnabled(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newDeviceTestUser(t, store, true)

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	ctx, cancel := scope.WithCancel(t.Context())
	defer cancel()
	q.Start(ctx)

	h := &loginHTTP{
		store:  store,
		emails: q,
		composer: &messages.Composer{
			From:    "no-reply@onlylogins.net",
			BaseURL: "https://onlylogins.net",
		},
	}

	h.notifyAboutDevice(ctx, id, "Chrome 131 on macOS (desktop)")

	select {
	case m := <-sent:
		must.Eq(t, []string{"alice@example.com"}, m.Recipients())
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the new-device email")
	}
}

func TestLoginHTTP_newDeviceEmail_NotificationsDisabled(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newDeviceTestUser(t, store, false)

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	ctx, cancel := scope.WithCancel(t.Context())
	defer cancel()

	h := &loginHTTP{
		store:  store,
		emails: q,
		composer: &messages.Composer{
			From:    "no-reply@onlylogins.net",
			BaseURL: "https://onlylogins.net",
		},
	}

	h.notifyAboutDevice(ctx, id, "Chrome 131 on macOS (desktop)")

	must.Eq(t, 0, len(sent))
}
