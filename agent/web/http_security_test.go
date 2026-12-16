// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/pkg/tokens"
	"cattlecloud.net/onlylogins/pkg/totp"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
)

// newFactorsRouter wires the second-factor component handlers together with a
// shared enrollment store, wrapped by the session middleware.
func newFactorsRouter(t *testing.T, store database.Store, enrollments *tokens.Store[users.PendingEnrollment]) (*mux.Router, *mocks.Sessions) {
	t.Helper()

	scache := mocks.NewSessions()
	router := mux.NewRouter()

	router.Handle("/internal/factors/add", &factorsAddHTMX{
		log:         ulog.New("test"),
		store:       store,
		environment: testEnv(),
		enrollments: enrollments,
	})

	router.Handle("/internal/factors/confirm", &factorsConfirmHTMX{
		log:         ulog.New("test"),
		store:       store,
		environment: testEnv(),
		enrollments: enrollments,
	})

	router.Handle("/internal/factors/remove", &factorsRemoveHTMX{
		log:   ulog.New("test"),
		store: store,
	})

	return router, scache
}

func TestVerifyPassphrase(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newTestUser(t, store, "alice")

	t.Run("correct passphrase", func(t *testing.T) {
		err := verifyPassphrase(t.Context(), store, id, conceal.New("correct horse battery staple"))
		must.NoError(t, err)
	})

	t.Run("incorrect passphrase", func(t *testing.T) {
		err := verifyPassphrase(t.Context(), store, id, conceal.New("wrong but still long enough"))
		must.ErrorIs(t, err, database.ErrIncorrectCredentials)
	})
}

func TestFactorsAdd_ReturnsConfirmation(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newTestUser(t, store, "alice")

	enrollments := tokens.New[users.PendingEnrollment](time.Minute)
	router, scache := newFactorsRouter(t, store, enrollments)
	ss := session(router, scache)

	cookie := scache.Create(id, time.Minute)

	r := requestPost(t, "/internal/factors/add", cookie, url.Values{
		"label":      {"my phone"},
		"passphrase": {"correct horse battery staple"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "<svg")
	must.StrContains(t, body, "Manual")
	must.StrContains(t, body, "security-copy-btn")
	must.StrContains(t, body, `hx-post="/internal/factors/confirm"`)

	// the enrollment cookie is set
	var enrollCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == cookies.Enroll {
			enrollCookie = c
		}
	}
	must.NotNil(t, enrollCookie)
	must.Positive(t, len(enrollCookie.Value))
	must.Eq(t, "/internal/factors", enrollCookie.Path)
}

func TestFactorsAdd_RejectsWrongPassphrase(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newTestUser(t, store, "alice")

	enrollments := tokens.New[users.PendingEnrollment](time.Minute)
	router, scache := newFactorsRouter(t, store, enrollments)
	ss := session(router, scache)

	cookie := scache.Create(id, time.Minute)

	r := requestPost(t, "/internal/factors/add", cookie, url.Values{
		"label":      {"my phone"},
		"passphrase": {"wrong but still long enough"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), database.ErrIncorrectCredentials.Error())
	must.StrContains(t, w.Body.String(), `<span id="security-error" class="error" hx-swap-oob="true">`)
	must.StrNotContains(t, w.Body.String(), "<svg")
}

func TestFactorsConfirm_EnrollsFactor(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newTestUser(t, store, "alice")

	enrollments := tokens.New[users.PendingEnrollment](time.Minute)
	secret := totp.Secret()
	token := enrollments.Put(users.PendingEnrollment{UserID: id, Label: "my phone", Secret: secret})

	router, scache := newFactorsRouter(t, store, enrollments)
	ss := session(router, scache)

	sessionCookie := scache.Create(id, time.Minute)
	encCookie := mocks.NewTestCypher().Cookie()

	code := totp.Code(secret, time.Now())

	r := requestPost(t, "/internal/factors/confirm", sessionCookie, url.Values{
		"code": {code.Unveil()},
	})
	r.AddCookie(&http.Cookie{Name: cookies.Enroll, Value: token.Unveil()})
	r.AddCookie(encCookie)

	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/profile/security?added=my+phone", w.Header().Get("HX-Redirect"))

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	factors, ferr := store.Factors(mocks.NewTestCypher().Cypher()).List(ctx, id)
	must.NoError(t, ferr)
	must.Len(t, 1, factors)
	must.Eq(t, "my phone", factors[0].Label)
}

func TestSecurityRemove_RemovesFactor(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newTestUser(t, store, "alice")

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	secret := totp.Secret()
	must.NoError(t, store.Factors(mocks.NewTestCypher().Cypher()).Add(ctx, id, "my phone", secret))

	factors, ferr := store.Factors(mocks.NewTestCypher().Cypher()).List(ctx, id)
	must.NoError(t, ferr)
	must.Len(t, 1, factors)
	factorID := factors[0].ID

	enrollments := tokens.New[users.PendingEnrollment](time.Minute)
	router, scache := newFactorsRouter(t, store, enrollments)
	ss := session(router, scache)

	cookie := scache.Create(id, time.Minute)

	r := requestPost(t, "/internal/factors/remove", cookie, url.Values{
		"id":         {strconv.Itoa(int(factorID))},
		"passphrase": {"correct horse battery staple"},
	})
	r.AddCookie(mocks.NewTestCypher().Cookie())

	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/profile/security", w.Header().Get("HX-Redirect"))

	after, aerr := store.Factors(mocks.NewTestCypher().Cypher()).List(ctx, id)
	must.NoError(t, aerr)
	must.Len(t, 0, after)
}

// ensure the security page handler is a normal consumer (so it is wired with
// the session middleware in production routing).
func TestSecurityHTTP_IsNormalConsumer(t *testing.T) {
	t.Parallel()

	h := &securityHTTP{}
	must.Eq(t, normal, h.Consumer())
	must.Eq(t, "/profile/security", h.Path())
	must.Eq(t, []string{http.MethodGet}, h.Methods())
}

func TestSecurityHTTP_RendersPage(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	id := newTestUser(t, store, "alice")

	router := mux.NewRouter()
	router.Handle("/profile/security", &securityHTTP{
		log:   ulog.New("test"),
		store: store,
		html:  ui.Load("security.html"),
	})

	scache := mocks.NewSessions()
	ss := session(router, scache)

	cookie := scache.Create(id, time.Minute)

	r := requestGet(t, "/profile/security", cookie)
	r.AddCookie(mocks.NewTestCypher().Cookie())

	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, "Authenticators")
	must.StrContains(t, body, "Add an authenticator")
	must.StrContains(t, body, `autocomplete="off"`)
}
