// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/hack/mocks"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

// makeGenerateMux wires the /tools/generate endpoint into a fresh mux router
// with a session cache ready for creating test cookies.
func makeGenerateMux(t *testing.T) (*mux.Router, *mocks.Sessions) {
	t.Helper()

	env := runtime.Setup(&runtime.Config{
		Domain:      "test.local",
		Environment: "local",
	})

	scache := mocks.NewSessions()
	router := mux.NewRouter()

	router.Handle((&generateHTTP{}).Path(), &generateHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       mockdb.Open(t),
		html:        ui.Load("generate.html"),
	})

	return router, scache
}

func TestGenerate_ServeHTTP_GET(t *testing.T) {
	t.Parallel()

	router, scache := makeGenerateMux(t)
	ss := session(router, scache)

	r := requestGet(t, "/tools/generate", nil)
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	body := w.Body.String()
	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, body, `<div class="middle generate">`)
	must.StrContains(t, body, `hx-post="/tools/generate"`)
	must.StrContains(t, body, `name="length"`)
	must.StrContains(t, body, `name="charset" value="lower"`)
}

func TestGenerate_ServeHTTP_POST(t *testing.T) {
	t.Parallel()

	router, scache := makeGenerateMux(t)
	ss := session(router, scache)

	r := requestPost(t, "/tools/generate", nil, url.Values{
		"length":  {"20"},
		"charset": {"lower", "upper", "digits", "symbols"},
		"exclude": {"on"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	body := w.Body.String()
	must.StrContains(t, body, `class="generated"`)
	must.StrContains(t, body, `data-password="`)
	must.StrContains(t, body, `class="generate-value"`)
	must.StrContains(t, body, `strength-`)
	must.StrContains(t, body, `bits`)
}

func TestGenerate_ServeHTTP_POST_no_charsets(t *testing.T) {
	t.Parallel()

	router, scache := makeGenerateMux(t)
	ss := session(router, scache)

	// no charset values must default to lowercase + uppercase, not error
	r := requestPost(t, "/tools/generate", nil, url.Values{
		"length": {"16"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `class="generated"`)
}

func TestGenerate_ServeHTTP_POST_exclude_unchecked(t *testing.T) {
	t.Parallel()

	router, scache := makeGenerateMux(t)
	ss := session(router, scache)

	// an unchecked "exclude" checkbox sends no value; it must not error
	r := requestPost(t, "/tools/generate", nil, url.Values{
		"length":  {"16"},
		"charset": {"lower"},
	})
	w := httptest.NewRecorder()
	ss.ServeHTTP(w, r)

	must.Eq(t, http.StatusOK, w.Code)
	must.StrContains(t, w.Body.String(), `class="generated"`)
}
