// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/migrations"
	"cattlecloud.net/onlylogins/pkg/migrations/onepassword"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/ignore"
)

// onepasswordMigrationSummary combines the outcome of writing migrated values
// into the account with the count of unsupported 1Password features that were
// skipped.
type onepasswordMigrationSummary struct {
	migrations.Summary
	Skipped onepassword.Skipped
}

type onepasswordMigrateContent struct {
	Summary *onepasswordMigrationSummary
	Err     string
}

type onepasswordMigrateHTTP struct {
	log         *ulog.Log
	environment runtime.Environment
	store       database.Store
	html        *template.Template
}

func (h *onepasswordMigrateHTTP) Path() string {
	return "/tools/migrate/1password"
}

func (h *onepasswordMigrateHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *onepasswordMigrateHTTP) Metric() string {
	return "migrate_onepassword"
}

func (h *onepasswordMigrateHTTP) Consumer() consumer {
	return normal
}

func (h *onepasswordMigrateHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *onepasswordMigrateHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return perr
	}

	head := &pages.Head{
		Title:       format.PageTitle("Migrate from 1Password"),
		Styles:      []string{"import.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	middle := new(onepasswordMigrateContent)

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *onepasswordMigrateHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)
	if !session.Active() {
		return login(h.log, w, r)
	}

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return abort(h.log, w, perr)
	}

	cypher, verr := getCypher(r)
	if verr != nil {
		return login(h.log, w, r)
	}

	// limit the request body to a resonable ceiling before parsing
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)

	// open the uploaded file from form name
	file, _, ferr := r.FormFile("file")
	if ferr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(ferr, &maxErr) {
			return h.render(w, r, profile, &onepasswordMigrateContent{
				Err: "export file is too large",
			})
		}
		return h.render(w, r, profile, &onepasswordMigrateContent{
			Err: "choose a 1Password 1PUX export file to upload",
		})
	}
	defer ignore.Close(file)

	// decode the uploaded 1Password export
	export, derr := onepassword.Decode(file)
	if derr != nil {
		return h.render(w, r, profile, &onepasswordMigrateContent{
			Err: fmt.Sprintf("unable to read 1Password export: %v", derr),
		})
	}

	// parse the remaining form fields; must run after FormFile above, which is
	// what populates r.Form for multipart requests
	var overwrite bool
	forms.MustParse(r, forms.Schema{
		"overwrite": forms.BoolOr(&overwrite, false),
	})

	// convert the 1Password export and import the result
	ee, skipped := onepassword.Convert(export)
	summary := migrations.Import(ctx, h.store, session.Identity(), cypher, ee, overwrite)

	return h.render(w, r, profile, &onepasswordMigrateContent{
		Summary: &onepasswordMigrationSummary{
			Summary: summary,
			Skipped: *skipped,
		},
	})
}

// render executes the migration page template with the given content
func (h *onepasswordMigrateHTTP) render(
	w http.ResponseWriter,
	r *http.Request,
	profile *users.Profile,
	content *onepasswordMigrateContent,
) error {
	session := middles.GetSession[users.Identity](r)

	head := &pages.Head{
		Title:       format.PageTitle("Migrate from 1Password"),
		Styles:      []string{"import.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, content).Execute(w, session)
}

func (h *onepasswordMigrateHTTP) description() string {
	const text = `
	Migrate logins, secure notes, and passwords from a 1Password 1PUX export
	into OnlyLogins.`
	return format.PageDescription(text)
}
