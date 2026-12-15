// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"time"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/onlylogins/pkg/sessions"
	"cattlecloud.net/onlylogins/pkg/sessions/cookies"
	"cattlecloud.net/onlylogins/pkg/users"
)

// slidingSession re-issues the session and encryption cookies with a fresh
// expiry on each authenticated request, implementing sliding (idle-based)
// expiration.
type slidingSession struct {
	next   http.Handler
	slider sessions.Slider
	secure bool
	now    func() time.Time
}

// sliding wraps next with the sliding-session middleware.
func (a *Application) sliding(next http.Handler) *slidingSession {
	return &slidingSession{
		next:   next,
		slider: a.scache,
		secure: a.environment.NonLocal(),
		now:    time.Now,
	}
}

func (s *slidingSession) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// pages and HTMX fragments render decrypted secrets; never let them cache
	webtools.DisableCacheControl(w)

	// only authenticated requests slide the cookies
	if sess := middles.GetSession[users.Identity](r); sess.Active() {
		// slide the session cookie
		http.SetCookie(w, s.slider.Slide(sess.Identity(), sess.Token(), sessions.IdleTimeout))

		// slide the encryption cookie
		if enc, err := r.Cookie(cookies.Encryption); err == nil {
			enc.Path = "/"
			enc.HttpOnly = true
			enc.Expires = s.now().Add(sessions.IdleTimeout)
			enc.SameSite = http.SameSiteStrictMode
			enc.Secure = s.secure
			http.SetCookie(w, enc)
		}
	}

	// continue to the next handlers
	s.next.ServeHTTP(w, r)
}

// expireSession removes the session server-side and clears the session and
// encryption cookies from the browser.
func expireSession(
	w http.ResponseWriter,
	log *ulog.Log,
	scache middles.Sessions[users.Identity],
	session identity.UserSession[users.Identity],
) {
	// delete the session token server-side
	if err := scache.Delete(session.Token()); err != nil {
		log.E.Fmt("unable to delete session: %v", err)
	}

	// delete the user encryption cookie
	http.SetCookie(w, &http.Cookie{
		Name:     cookies.Encryption,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
	})

	// delete the user session cookie
	http.SetCookie(w, &http.Cookie{
		Name:     cookies.Session,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
	})
}
