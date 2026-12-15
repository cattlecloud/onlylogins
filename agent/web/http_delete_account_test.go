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
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/pkg/payments"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

const testUserPassphrase = "correct horse battery staple"

func newDeleteAccountRouter(t *testing.T, store database.Store) (*mux.Router, *mocks.Sessions) {
	t.Helper()

	scache := mocks.NewSessions()
	router := mux.NewRouter()
	router.Handle("/profile/delete", &deleteAccountHTTP{
		log:     ulog.New("test"),
		store:   store,
		session: scache,
		html:    ui.Load("delete_account.html"),
	})

	return router, scache
}

func TestDeleteAccount_GET_NotLoggedIn(t *testing.T) {
	t.Parallel()

	router, scache := newDeleteAccountRouter(t, mockdb.Open(t))
	ss := session(router, scache)

	request := requestGet(t, "/profile/delete", nil)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusTemporaryRedirect, w.Code)
	must.Eq(t, "/login", w.Header().Get("Location"))
}

func TestDeleteAccount_GET_FreeUser(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "delete-me")
	cookie := scache.Create(uid, 1*time.Minute)

	request := requestGet(t, "/profile/delete", cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `<div class="middle delete-account">`)
	must.StrContains(t, body, `hx-post="/profile/delete"`)
	must.StrContains(t, body, `hx-confirm="Permanently delete your account?`)
	must.StrContains(t, body, `name="passphrase"`)
	must.StrContains(t, body, `autocomplete="current-password"`)
	must.StrContains(t, body, `>Permanently delete account</button>`)
	must.StrNotContains(t, body, `Your Patreon subscription must end`)
}

func TestDeleteAccount_GET_Subscriber(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "subscriber")
	setPatreonPlan(t, store, uid)
	cookie := scache.Create(uid, 1*time.Minute)

	request := requestGet(t, "/profile/delete", cookie)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `Your Patreon subscription must end before you can delete your account.`)
	must.StrContains(t, body, `href="/patreon"`)
	must.StrContains(t, body, `id="delete-account"`)
	must.StrNotContains(t, body, `hx-post="/profile/delete"`)
	must.StrNotContains(t, body, `name="passphrase"`)
}

func TestDeleteAccount_POST_NotLoggedIn(t *testing.T) {
	t.Parallel()

	router, scache := newDeleteAccountRouter(t, mockdb.Open(t))
	ss := session(router, scache)

	request := requestPost(t, "/profile/delete", nil, url.Values{
		"passphrase": {testUserPassphrase},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, "/login", w.Header().Get("HX-Redirect"))
}

func TestDeleteAccount_POST_WrongPassphrase(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "delete-me")
	cookie := scache.Create(uid, 1*time.Minute)

	request := requestPost(t, "/profile/delete", cookie, url.Values{
		"passphrase": {"not the right passphrase"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, "", w.Header().Get("HX-Redirect"))
	must.StrContains(t, w.Body.String(), `incorrect passphrase`)
	must.StrContains(t, w.Body.String(), `id="error"`)
	must.StrContains(t, w.Body.String(), `hx-swap-oob="true"`)

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	profile, err := store.Users().Lookup(ctx, uid)
	must.NoError(t, err)
	must.Eq(t, "delete-me", profile.Username)
}

func TestDeleteAccount_POST_MissingPassphrase(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "delete-me")
	cookie := scache.Create(uid, 1*time.Minute)

	request := requestPost(t, "/profile/delete", cookie, url.Values{})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, "", w.Header().Get("HX-Redirect"))
	must.StrContains(t, w.Body.String(), `enter your passphrase`)

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	profile, err := store.Users().Lookup(ctx, uid)
	must.NoError(t, err)
	must.Eq(t, "delete-me", profile.Username)
}

func TestDeleteAccount_POST_FreeUser(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "delete-me")
	cookie := scache.Create(uid, 1*time.Minute)

	request := requestPost(t, "/profile/delete", cookie, url.Values{
		"passphrase": {testUserPassphrase},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/", w.Header().Get("HX-Redirect"))

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	_, err := store.Users().Lookup(ctx, uid)
	must.Error(t, err)

	cleared := make(map[string]bool)
	for _, c := range w.Result().Cookies() {
		if c.Name == cookies.Session || c.Name == cookies.Encryption {
			cleared[c.Name] = c.Value == "" && !c.Expires.IsZero()
		}
	}
	must.True(t, cleared[cookies.Session])
	must.True(t, cleared[cookies.Encryption])
}

func TestDeleteAccount_POST_PatreonUserBlocked(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "subscriber")
	setPatreonPlan(t, store, uid)
	cookie := scache.Create(uid, 1*time.Minute)

	// the subscription may have started after the page was loaded; the
	// submission itself must refuse to delete the account
	request := requestPost(t, "/profile/delete", cookie, url.Values{
		"passphrase": {testUserPassphrase},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusOK, w.Code)
	must.Eq(t, "", w.Header().Get("HX-Redirect"))
	must.StrContains(t, w.Body.String(), `id="delete-account"`)
	must.StrContains(t, w.Body.String(), `Your Patreon subscription must end before you can delete your account.`)
	must.StrContains(t, w.Body.String(), `href="/patreon"`)
	must.StrNotContains(t, w.Body.String(), `hx-post="/profile/delete"`)

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	profile, err := store.Users().Lookup(ctx, uid)
	must.NoError(t, err)
	must.Eq(t, "subscriber", profile.Username)
}

func TestDeleteAccount_POST_CanceledSubscription(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	router, scache := newDeleteAccountRouter(t, store)
	ss := session(router, scache)

	uid := newTestUser(t, store, "ex-subscriber")
	setPatreonPlan(t, store, uid)

	ctx, cancel := scope.TTL(testwait)
	t.Cleanup(cancel)

	// the subscription is canceled and the plan is downgraded to free
	err := store.Stripe().UpsertSubscription(ctx, &payments.UpdateStripeSubscription{
		User: uid,
		Plan: records.PlansFree,
		Sub: &payments.StripeSubscription{
			SubscriptionID:   "sub_test123",
			PriceID:          "price_patreon",
			Status:           "canceled",
			CurrentPeriodEnd: 0,
		},
	})
	must.NoError(t, err)

	cookie := scache.Create(uid, 1*time.Minute)

	request := requestPost(t, "/profile/delete", cookie, url.Values{
		"passphrase": {testUserPassphrase},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/", w.Header().Get("HX-Redirect"))

	_, err = store.Users().Lookup(ctx, uid)
	must.Error(t, err)
}
