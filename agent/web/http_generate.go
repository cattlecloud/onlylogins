// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"html/template"
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/generate"
	"cattlecloud.net/onlylogins/pkg/users"
	"cattlecloud.net/onlylogins/ui"
)

type generateHTTP struct {
	log         *ulog.Log
	environment runtime.Environment
	store       database.Store
	html        *template.Template
}

func (h *generateHTTP) Path() string {
	return "/tools/generate"
}

func (h *generateHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *generateHTTP) Metric() string {
	return "generate"
}

func (h *generateHTTP) Consumer() consumer {
	return normal
}

func (h *generateHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *generateHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return perr
	}

	head := &pages.Head{
		Title:       format.PageTitle("Generate"),
		Styles:      []string{"generate.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	middle := struct{}{}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

// post creates a new random value, returning it as an HTMX component.
func (h *generateHTTP) post(_ scope.C, w http.ResponseWriter, r *http.Request) error {
	// get the form values
	options := h.fields(r)

	// generate the password
	result := generate.Generate(options)

	// the value is a secret; do not let it linger in any cache
	webtools.DisableCacheControl(w)

	return htmx.Write(w, &htmx.Template{
		FS:       htmx.FS(ui.HTMX, "parts"),
		Filename: "generate_result.html",
		Fields:   result,
		Funcs:    template.FuncMap{"Mask": format.Mask},
	})
}

// fields reads the generator form values out of the request
func (h *generateHTTP) fields(r *http.Request) *generate.Options {
	var (
		length   int
		charsets []generate.Charset
		exclude  bool
	)

	forms.MustParse(r, forms.Schema{
		"length":  forms.Int(&length),
		"charset": forms.StringsOr(&charsets, nil),
		"exclude": forms.BoolOr(&exclude, false),
	})

	if len(charsets) == 0 {
		charsets = append(charsets, generate.CharsetLower, generate.CharsetUpper)
	}

	return &generate.Options{
		Length:   length,
		Charsets: charsets,
		Exclude:  exclude,
	}
}

func (h *generateHTTP) description() string {
	const text = `	
	Generate a random password with the password generator tool only on
	OnlyLogins. Choose the length, the character sets, and the output format.`
	return format.PageDescription(text)
}
