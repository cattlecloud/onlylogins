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
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/BurntSushi/toml"
	"github.com/shoenig/ignore"
)

// maxImportBytes bounds the size of an uploaded backup file
const maxImportBytes = 8 << 20 // 8 MiB

// importContent is the middle-section data for the import page
type importContent struct {
	Summary *migrations.Summary
	Err     string
}

type importHTTP struct {
	log         *ulog.Log
	environment runtime.Environment
	store       database.Store
	html        *template.Template
}

func (h *importHTTP) Path() string {
	return "/tools/import"
}

func (h *importHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *importHTTP) Metric() string {
	return "import"
}

func (h *importHTTP) Consumer() consumer {
	return normal
}

func (h *importHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *importHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return perr
	}

	head := &pages.Head{
		Title:       format.PageTitle("Import"),
		Styles:      []string{"import.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	middle := new(importContent)

	return pages.New[identity.UserSession[users.Identity]](h.html, head, middle).Execute(w, session)
}

func (h *importHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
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

	// limit the request body to a reasonable ceiling before parsing
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)

	// open the uploaded file from form name
	file, _, ferr := r.FormFile("file")
	if ferr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(ferr, &maxErr) {
			return h.render(w, r, profile, &importContent{
				Err: "backup file is too large",
			})
		}
		return h.render(w, r, profile, &importContent{
			Err: "choose a TOML backup file to upload",
		})
	}
	defer ignore.Close(file)

	// decode uploaded file
	var ee sitecontent.ExportEverything
	if _, derr := toml.NewDecoder(file).Decode(&ee); derr != nil {
		return h.render(w, r, profile, &importContent{
			Err: fmt.Sprintf("unable to read backup file: %v", derr),
		})
	}

	// parse the remaining form fields; must run after FormFile above, which is
	// what populates r.Form for multipart requests
	var (
		overwrite bool
		different bool
	)
	forms.MustParse(r, forms.Schema{
		"overwrite":         forms.BoolOr(&overwrite, false),
		"different-account": forms.BoolOr(&different, false),
	})

	// inhibit importing from a different account unleess the user has
	// explicitly chosen to do so (e.g. migration)
	if !different && ee.Username != profile.Username {
		return h.render(w, r, profile, &importContent{
			Err: "this backup belongs to a different account",
		})
	}

	// actually do the import
	summary := migrations.Import(ctx, h.store, session.Identity(), cypher, &ee, overwrite)

	return h.render(w, r, profile, &importContent{Summary: &summary})
}

// render executes the import page template with the given content
func (h *importHTTP) render(
	w http.ResponseWriter,
	r *http.Request,
	profile *users.Profile,
	content *importContent,
) error {
	session := middles.GetSession[users.Identity](r)

	head := &pages.Head{
		Title:       format.PageTitle("Import"),
		Styles:      []string{"import.css"},
		Canonical:   h.environment.Canonical("%s", h.Path()),
		Description: h.description(),
		Profile:     profile,
	}

	return pages.New[identity.UserSession[users.Identity]](h.html, head, content).Execute(w, session)
}

func (h *importHTTP) description() string {
	const text = `
	Restore a previously exported TOML backup into your account, recreating
	missing folders and documents and optionally overwriting conflicts.`
	return format.PageDescription(text)
}
