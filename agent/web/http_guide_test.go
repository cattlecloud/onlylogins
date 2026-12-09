// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/hack/mocks/mockdb"
	"cattlecloud.net/onlylogins/ui"
	"github.com/gorilla/mux"
	"github.com/shoenig/test/must"
)

func TestGuide_ServeHTTP(t *testing.T) {
	t.Parallel()

	env := runtime.Setup(&runtime.Config{
		Domain:      "test.local",
		Environment: "local",
	})

	store := mockdb.Open(t)
	routes := mux.NewRouter()
	routes.Handle("/guides/{name}", &guideHTTP{
		log:         ulog.New("test"),
		environment: env,
		store:       store,
		guides: map[string]*template.Template{
			"preparation": ui.Load("preparation.html"),
			"setup":       ui.Load("setup.html"),
			"ubuntu":      ui.Load("ubuntu.html"),
			"operation":   ui.Load("operation.html"),
		},
	})

	t.Run("preparation", func(t *testing.T) {
		request := requestGet(t, "/guides/preparation", nil)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, request)
		must.StrContains(t, w.Body.String(), `<div class="middle preparation">`)
	})

	t.Run("setup", func(t *testing.T) {
		request := requestGet(t, "/guides/setup", nil)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, request)
		must.StrContains(t, w.Body.String(), `<div class="middle setup">`)
	})

	t.Run("ubuntu", func(t *testing.T) {
		request := requestGet(t, "/guides/ubuntu", nil)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, request)
		must.StrContains(t, w.Body.String(), `<div class="middle ubuntu">`)
	})

	t.Run("operation", func(t *testing.T) {
		request := requestGet(t, "/guides/operation", nil)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, request)
		must.StrContains(t, w.Body.String(), `<div class="middle operation">`)
	})

	t.Run("unknown", func(t *testing.T) {
		request := requestGet(t, "/guides/nope", nil)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, request)
		must.Eq(t, http.StatusNotFound, w.Code)
	})
}
