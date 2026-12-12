// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"fmt"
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
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/VictoriaMetrics/metrics"
	"github.com/gorilla/mux"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/test/must"
	"oss.indeed.com/go/libemail"
)

func TestVault_InviteMember(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	bobID, _ := newPassphraseUser(t, store, "bob", "bob-passphrase-123")

	handler := newVaultHandler(t, store, cypher.Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodGet, http.MethodPost, http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid), cookie, url.Values{
		"username": {"bob"},
		"role":     {"2"},
	})
	request.AddCookie(cypher.Cookie())

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid), w.Header().Get("HX-Redirect"))

	// bob now has a pending invitation with the member role
	invitations, err := store.Vaults().Invitations(t.Context(), bobID)
	must.NoError(t, err)
	must.Len(t, 1, invitations)
	must.Eq(t, uid, invitations[0].Vault)
	must.Eq(t, records.VaultRoleMember, invitations[0].Role)
}

// newNotifiableUser creates a user who has security notifications enabled.
func newNotifiableUser(t *testing.T, store database.Store, username string) users.Identity {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	salt := encrypt.Salt()
	pass := conceal.New(username + "-passphrase-123")
	key := encrypt.DeriveKey(pass, salt)
	verifier := encrypt.MakeVerifier(key)

	id, err := store.Users().Create(ctx, &users.CreateUserRequest{
		Email:         username + "@example.com",
		Username:      username,
		Salt:          salt,
		Passphrase:    pass,
		Notifications: true,
	}, verifier)
	must.NoError(t, err)
	must.Positive(t, id)
	return id
}

func TestVault_InviteMember_Email(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	bobID := newNotifiableUser(t, store, "bob")

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	ctx, cancel := scope.WithCancel(t.Context())
	defer cancel()
	q.Start(ctx)

	handler := newVaultHandler(t, store, cypher.Cypher())
	handler.emails = q

	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid), cookie, url.Values{
		"username": {"bob"},
		"role":     {"2"},
	})
	request.AddCookie(cypher.Cookie())

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)
	must.Eq(t, http.StatusFound, w.Code)

	select {
	case m := <-sent:
		msg, ok := m.(*libemail.HTMLEmail)
		must.True(t, ok)
		must.Eq(t, []string{"bob@example.com"}, msg.To)
		must.Eq(t, "You've been invited to a vault on OnlyLogins", msg.Subject)
		must.StrContains(t, msg.TextBody, "https://onlylogins.net/login")
		must.StrNotContains(t, msg.TextBody, "/vaults/")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the invitation email")
	}

	// the invitation still exists for bob
	invitations, err := store.Vaults().Invitations(t.Context(), bobID)
	must.NoError(t, err)
	must.Len(t, 1, invitations)
}

func TestVault_InviteMember_EmailDisabled(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	newPassphraseUser(t, store, "bob", "bob-passphrase-123")

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	handler := newVaultHandler(t, store, cypher.Cypher())
	handler.emails = q

	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid), cookie, url.Values{
		"username": {"bob"},
		"role":     {"2"},
	})
	request.AddCookie(cypher.Cookie())

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)
	must.Eq(t, http.StatusFound, w.Code)

	// notifications are disabled, so no email is queued
	must.Eq(t, 0, len(sent))
}

func TestVault_Invite_UnknownUser(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := newVaultHandler(t, store, cypher.Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid), cookie, url.Values{
		"username": {"does-not-exist"},
		"role":     {"2"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	// the error is targeted at the invite form's own error slot
	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="invite-error" class="error" hx-swap-oob="true">`)
	must.StrContains(t, w.Body.String(), "no user with that username")
}

func TestVault_InviteSelf(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	handler := newVaultHandler(t, store, cypher.Cypher())
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestPost(t, "/vaults/"+string(uid), cookie, url.Values{
		"username": {"_nobody"},
		"role":     {"2"},
	})
	request.AddCookie(cypher.Cookie())
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	// the error is targeted at the invite form's own error slot
	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `<span id="invite-error" class="error" hx-swap-oob="true">`)
	must.StrContains(t, w.Body.String(), "cannot invite yourself")

	// no invitation was created for the owner
	ctx, cancel := scope.TTL(testwait)
	defer cancel()
	invitations, err := store.Vaults().Invitations(ctx, mocks.Nobody)
	must.NoError(t, err)
	must.Len(t, 0, invitations)
}

func TestVault_AcceptInvitation(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	bobID, _ := newPassphraseUser(t, store, "bob", "bob-passphrase-123")

	// seed a pending invitation for bob via the database layer
	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	vault, err := store.Vaults().Get(ctx, mocks.Nobody, uid)
	must.NoError(t, err)
	vk, uerr := encrypt.Unwrap(vault.WrappedKey, cypher.Cypher())
	must.NoError(t, uerr)
	serverWrapped, werr := encrypt.Wrap(vk, cypher.Cypher())
	must.NoError(t, werr)
	must.NoError(t, store.Vaults().Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    mocks.Nobody,
		Invitee:    bobID,
		Role:       records.VaultRoleMember,
		WrappedKey: serverWrapped,
	}))

	invitations, ierr := store.Vaults().Invitations(ctx, bobID)
	must.NoError(t, ierr)
	must.Len(t, 1, invitations)
	invitationID := invitations[0].ID

	handler := &vaultInvitationHTTP{
		log:    ulog.New("test"),
		store:  store,
		cypher: cypher.Cypher(),
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/invitations/{invitation}", ss).Methods(http.MethodPost)

	cookie := ss.Sessions.Create(bobID, 1*time.Minute)

	request := requestPost(t, fmt.Sprintf("/vaults/invitations/%d", invitationID), cookie, nil)
	request.AddCookie(cypher.Cookie())

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults", w.Header().Get("HX-Redirect"))

	// bob is now a member of the vault
	list, lerr := store.Vaults().List(ctx, bobID)
	must.NoError(t, lerr)
	must.Len(t, 1, list)
	must.Eq(t, uid, list[0].UID)

	// the invitation is consumed
	invitations, ierr = store.Vaults().Invitations(ctx, bobID)
	must.NoError(t, ierr)
	must.Len(t, 0, invitations)
}

// addVaultMember makes member a member of the given vault via invite + accept
// at the database layer.
func addVaultMember(t *testing.T, store database.Store, cypher mocks.TestCypher, uid records.VaultsUnique, member users.Identity) {
	t.Helper()

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	vault, err := store.Vaults().Get(ctx, mocks.Nobody, uid)
	must.NoError(t, err)
	vk, uerr := encrypt.Unwrap(vault.WrappedKey, cypher.Cypher())
	must.NoError(t, uerr)
	serverWrapped, werr := encrypt.Wrap(vk, cypher.Cypher())
	must.NoError(t, werr)
	must.NoError(t, store.Vaults().Invite(ctx, &sitecontent.InviteMemberRequest{
		Vault:      uid,
		Inviter:    mocks.Nobody,
		Invitee:    member,
		Role:       records.VaultRoleMember,
		WrappedKey: serverWrapped,
	}))
	invitations, ierr := store.Vaults().Invitations(ctx, member)
	must.NoError(t, ierr)
	must.Len(t, 1, invitations)
	acceptedVK, aerr := encrypt.Unwrap(invitations[0].WrappedKey, cypher.Cypher())
	must.NoError(t, aerr)
	memberWrapped, werr := encrypt.Wrap(acceptedVK, cypher.Cypher())
	must.NoError(t, werr)
	must.NoError(t, store.Vaults().Accept(ctx, &sitecontent.AcceptInvitationRequest{
		Invitation: invitations[0].ID,
		Invitee:    member,
		WrappedKey: memberWrapped,
	}))
}

func TestVault_RemoveMember(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	bobID, _ := newPassphraseUser(t, store, "bob", "bob-passphrase-123")
	addVaultMember(t, store, cypher, uid, bobID)

	ctx, cancel := scope.TTL(testwait)
	defer cancel()

	handler := &vaultMemberHTTP{
		log:      ulog.New("test"),
		store:    store,
		emails:   emails.New(metrics.NewSet(), emails.Null()),
		composer: &messages.Composer{From: "no-reply@onlylogins.net", BaseURL: "https://onlylogins.net"},
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/members/{username}", ss).Methods(http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/vaults/"+string(uid)+"/members/bob", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)

	must.Eq(t, http.StatusFound, w.Code)
	must.Eq(t, "/vaults/"+string(uid), w.Header().Get("HX-Redirect"))

	// bob is no longer a member
	members, merr := store.Vaults().Members(ctx, mocks.Nobody, uid)
	must.NoError(t, merr)
	must.Len(t, 1, members)
	must.Eq(t, "_nobody", members[0].Username)
}

func TestVault_RemoveMember_Email(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	bobID := newNotifiableUser(t, store, "bob")
	addVaultMember(t, store, cypher, uid, bobID)

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	ctx, cancel := scope.WithCancel(t.Context())
	defer cancel()
	q.Start(ctx)

	handler := &vaultMemberHTTP{
		log:    ulog.New("test"),
		store:  store,
		emails: q,
		composer: &messages.Composer{
			From:    "no-reply@onlylogins.net",
			BaseURL: "https://onlylogins.net",
		},
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/members/{username}", ss).Methods(http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/vaults/"+string(uid)+"/members/bob", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)
	must.Eq(t, http.StatusFound, w.Code)

	select {
	case m := <-sent:
		msg, ok := m.(*libemail.HTMLEmail)
		must.True(t, ok)
		must.Eq(t, []string{"bob@example.com"}, msg.To)
		must.Eq(t, "You've been removed from a vault on OnlyLogins", msg.Subject)
		must.StrContains(t, msg.TextBody, "https://onlylogins.net/login")
		must.StrNotContains(t, msg.TextBody, "/vaults/")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the removal email")
	}
}

func TestVault_RemoveMember_EmailDisabled(t *testing.T) {
	t.Parallel()

	store := mockdb.Open(t)
	cypher := mocks.NewTestCypher()
	uid := createVault(t, store, cypher)

	bobID, _ := newPassphraseUser(t, store, "bob", "bob-passphrase-123")
	addVaultMember(t, store, cypher, uid, bobID)

	sent := make(chan libemail.Message, 1)
	q := emails.New(metrics.NewSet(), &recordingSender{sent: sent})

	handler := &vaultMemberHTTP{
		log:    ulog.New("test"),
		store:  store,
		emails: q,
		composer: &messages.Composer{
			From:    "no-reply@onlylogins.net",
			BaseURL: "https://onlylogins.net",
		},
	}
	scache := mocks.NewSessions()
	ss := session(handler, scache)

	routes := mux.NewRouter()
	routes.Handle("/vaults/{vault}/members/{username}", ss).Methods(http.MethodDelete)

	cookie := ss.Sessions.Create(mocks.Nobody, 1*time.Minute)

	request := requestDelete(t, "/vaults/"+string(uid)+"/members/bob", cookie)
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, request)
	must.Eq(t, http.StatusFound, w.Code)

	// notifications are disabled, so no email is queued
	must.Eq(t, 0, len(sent))
}
