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
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/BurntSushi/toml"
	"github.com/hashicorp/go-set/v3"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/ignore"
	"github.com/shoenig/lang"
)

// maxImportBytes bounds the size of an uploaded backup file
const maxImportBytes = 8 << 20 // 8 MiB

// importSummary records the outcome of an import
type importSummary struct {
	FoldersCreated       int
	DocumentsCreated     int
	DocumentsOverwritten int
	DocumentsSkipped     int
	ValuesAdded          int
	Errors               []string
}

// importContent is the middle-section data for the import page
type importContent struct {
	Summary *importSummary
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

	// limit the request body to a sane ceiling before parsing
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
	summary := h.doImports(ctx, session.Identity(), cypher, &ee, overwrite)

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

// doImports merges the contents of a parsed backup into the user's account
//
// The folders are matched by slug and documents by name within a folder. Any
// missing items are always created. When overwite is true, an existing
// document's entire contents are replaced with the backup values. Otherwise
// a pre-existing document's contents are left untouched. The import never
// deletes data that exists online but is absent from the backup.
//
// Errors are tracked per-document and do not inhibit uploading additional
// documents.
func (h *importHTTP) doImports(
	ctx scope.C,
	user users.Identity,
	cypher encrypt.Cypher,
	ee *sitecontent.ExportEverything,
	overwrite bool,
) importSummary {
	var sum importSummary

	existing, ferr := h.store.Folders().List(ctx, user)
	if ferr != nil {
		sum.Errors = append(sum.Errors, ferr.Error())
		return sum
	}

	folders := lang.Invert(existing, func(f *sitecontent.Folder) string {
		return f.Slug
	})

	for _, exportFolder := range ee.Folders {
		slug := sitecontent.Slugify(exportFolder.Name)

		folder, exists := folders[slug]
		if !exists {
			request := &sitecontent.CreateFolderRequest{
				User:  user,
				Label: exportFolder.Name,
				Slug:  slug,
				Icon:  0,
			}
			if err := request.Validate(); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("folder %q: %v", exportFolder.Name, err))
				continue
			}
			if err := h.store.Folders().Create(ctx, request); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("folder %q: %v", exportFolder.Name, err))
				continue
			}
			sum.FoldersCreated++
			folder = &sitecontent.Folder{Slug: slug, Label: exportFolder.Name}
			folders[slug] = folder
		}

		documents, derr := h.store.Documents().List(ctx, &sitecontent.ListDocumentsRequest{
			User:   user,
			Folder: folder.Slug,
		})
		if derr != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("folder %q: %v", exportFolder.Name, derr))
			continue
		}

		docs := set.FromFunc(documents, func(document *sitecontent.DocumentListing) string {
			return document.Slug
		})

		for _, exportDocument := range exportFolder.Documents {
			dslug := sitecontent.Slugify(exportDocument.Name)

			exists := docs.Contains(dslug)
			if exists && !overwrite {
				sum.DocumentsSkipped++
				continue
			}

			if exists {
				// overwrite: remove the existing document and re-create
				id, rerr := h.store.Documents().Resolve(ctx, &sitecontent.GetDocumentRequest{
					User:     user,
					Folder:   folder.Slug,
					Document: dslug,
				})
				if rerr != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, rerr))
					continue
				}
				if derr := h.store.Documents().Delete(ctx, &sitecontent.DeleteDocumentRequest{
					ID:   id,
					User: user,
				}); derr != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, derr))
					continue
				}
			}

			if err := h.createDocument(ctx, user, folder.Slug, exportDocument.Name, dslug); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
				continue
			}

			if exists {
				sum.DocumentsOverwritten++
			} else {
				sum.DocumentsCreated++
				docs.Insert(dslug)
			}

			sum.ValuesAdded += h.populate(ctx, user, folder.Slug, dslug, cypher, exportDocument, &sum)
		}
	}

	return sum
}

// createDocument inserts a fresh document row from a backup entry
func (h *importHTTP) createDocument(
	ctx scope.C,
	user users.Identity,
	folder,
	label,
	slug string,
) error {
	request := &sitecontent.CreateDocumentRequest{
		User:   user,
		Folder: folder,
		Label:  label,
		Slug:   slug,
	}
	if err := request.Validate(); err != nil {
		return err
	}
	_, err := h.store.Documents().Create(ctx, request)
	return err
}

// populate writes the fields of a single backup document into a document
func (h *importHTTP) populate(
	ctx scope.C,
	user users.Identity,
	folderSlug string,
	documentSlug string,
	cypher encrypt.Cypher,
	exportDocument *sitecontent.ExportDocument,
	sum *importSummary,
) int {
	added := 0

	encrypt := func(value string) *conceal.Bytes {
		ciphertext, err := cypher.Encrypt(conceal.New(value))
		if err != nil {
			return nil
		}
		return ciphertext
	}

	for _, url := range exportDocument.Weblinks {
		request := &sitecontent.CreateWeblinkRequest{
			User:     user,
			Folder:   folderSlug,
			Document: documentSlug,
			URL:      url,
		}
		if err := request.Validate(); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		request.Encrypted = encrypt(request.URL)
		if request.Encrypted == nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: unable to encrypt weblink", exportDocument.Name))
			continue
		}
		if _, err := h.store.Documents().CreateWeblink(ctx, request); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		added++
	}

	for _, username := range exportDocument.Usernames {
		request := &sitecontent.CreateUsernameRequest{
			User:     user,
			Folder:   folderSlug,
			Document: documentSlug,
			Username: username,
		}
		if err := request.Validate(); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		request.Encrypted = encrypt(request.Username)
		if request.Encrypted == nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: unable to encrypt username", exportDocument.Name))
			continue
		}
		if _, err := h.store.Documents().CreateUsername(ctx, request); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		added++
	}

	for _, password := range exportDocument.Passwords {
		if err := sitecontent.ValidatePassword(password); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		request := &sitecontent.CreatePasswordRequest{
			User:      user,
			Folder:    folderSlug,
			Document:  documentSlug,
			Encrypted: encrypt(password),
		}
		if request.Encrypted == nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: unable to encrypt password", exportDocument.Name))
			continue
		}
		if _, err := h.store.Documents().CreatePassword(ctx, request); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		added++
	}

	for _, keyval := range exportDocument.Keyvals {
		if len(keyval) != 2 {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: malformed key/value pair", exportDocument.Name))
			continue
		}
		key, value := keyval[0], keyval[1]
		request := &sitecontent.CreateKeyvalRequest{
			User:     user,
			Folder:   folderSlug,
			Document: documentSlug,
			Key:      key,
		}
		if err := request.Validate(); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		if err := sitecontent.ValidateKeyvalValue(value); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		request.Encrypted = encrypt(value)
		if request.Encrypted == nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: unable to encrypt key/value pair", exportDocument.Name))
			continue
		}
		if _, err := h.store.Documents().CreateKeyval(ctx, request); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			continue
		}
		added++
	}

	if exportDocument.Note != "" {
		if err := sitecontent.ValidateNote(exportDocument.Note); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
		} else {
			request := &sitecontent.CreateNoteRequest{
				User:      user,
				Folder:    folderSlug,
				Document:  documentSlug,
				Encrypted: encrypt(exportDocument.Note),
			}
			if request.Encrypted == nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: unable to encrypt note", exportDocument.Name))
			} else if _, err := h.store.Documents().CreateNote(ctx, request); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			} else {
				added++
			}
		}
	}

	return added
}

func (h *importHTTP) description() string {
	const text = `
	Restore a previously exported TOML backup into your account, recreating
	missing folders and documents and optionally overwriting conflicts.`
	return format.PageDescription(text)
}
