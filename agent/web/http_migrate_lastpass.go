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
	"cattlecloud.net/onlylogins/pkg/migrations/lastpass"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/shoenig/ignore"
)

// lastpassMigrationSummary combines the outcome of writing migrated values
// into the account with the count of unsupported LastPass features that were
// skipped.
type lastpassMigrationSummary struct {
	migrations.Summary
	Skipped lastpass.Skipped
}

type lastpassMigrateContent struct {
	Summary *lastpassMigrationSummary
	Err     string
}

type lastpassMigrateHTTP struct {
	log         *ulog.Log
	environment runtime.Environment
	store       database.Store
	html        *template.Template
}

func (h *lastpassMigrateHTTP) Path() string {
	return "/tools/migrate/lastpass"
}

func (h *lastpassMigrateHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *lastpassMigrateHTTP) Metric() string {
	return "migrate_lastpass"
}

func (h *lastpassMigrateHTTP) Consumer() consumer {
	return normal
}

func (h *lastpassMigrateHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *lastpassMigrateHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return perr
	}

	head := &pages.Head{
		Title:       format.PageTitle("Migrate from LastPass"),
		Styles:      []string{"import.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	middle := new(lastpassMigrateContent)

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *lastpassMigrateHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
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
			return h.render(w, r, profile, &lastpassMigrateContent{
				Err: "export file is too large",
			})
		}
		return h.render(w, r, profile, &lastpassMigrateContent{
			Err: "choose a LastPass CSV export file to upload",
		})
	}
	defer ignore.Close(file)

	// decode the uploaded LastPass vault
	rows, derr := lastpass.Decode(file)
	if derr != nil {
		return h.render(w, r, profile, &lastpassMigrateContent{
			Err: fmt.Sprintf("unable to read LastPass export: %v", derr),
		})
	}

	// parse the remaining form fields; must run after FormFile above, which is
	// what populates r.Form for multipart requests
	overwrite := h.overwrite(r)

	// convert the LastPass vault and import the result
	ee, skipped := lastpass.Convert(rows)
	summary := migrations.Import(ctx, h.store, session.Identity(), cypher, ee, overwrite)

	return h.render(w, r, profile, &lastpassMigrateContent{
		Summary: &lastpassMigrationSummary{
			Summary: summary,
			Skipped: *skipped,
		},
	})
}

// overwrite extracts the overwrite checkbox from the migration form.
func (*lastpassMigrateHTTP) overwrite(r *http.Request) bool {
	var overwrite bool
	forms.MustParse(r, forms.Schema{
		"overwrite": forms.BoolOr(&overwrite, false),
	})
	return overwrite
}

// render executes the migration page template with the given content
func (h *lastpassMigrateHTTP) render(
	w http.ResponseWriter,
	r *http.Request,
	profile *users.Profile,
	content *lastpassMigrateContent,
) error {
	session := middles.GetSession[users.Identity](r)

	head := &pages.Head{
		Title:       format.PageTitle("Migrate from LastPass"),
		Styles:      []string{"import.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, content).Execute(w, session)
}

func (h *lastpassMigrateHTTP) description() string {
	const text = `
	Migrate logins and secure notes from a LastPass CSV export into OnlyLogins.`
	return format.PageDescription(text)
}
