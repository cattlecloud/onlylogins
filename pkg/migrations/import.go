// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package migrations

import (
	"fmt"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/hashicorp/go-set/v3"
	"github.com/shoenig/go-conceal"
	"github.com/shoenig/lang"
)

// Summary records the outcome of importing data into an account.
type Summary struct {
	FoldersCreated       int
	DocumentsCreated     int
	DocumentsOverwritten int
	DocumentsSkipped     int
	ValuesAdded          int
	Errors               []string
}

// Import merges the contents of a parsed backup into the user's account.
//
// It is shared by the backup import and the migrations tooling: the latter
// converts an external format into the ExportEverything shape and feeds it
// through here.
//
// The folders are matched by slug and documents by name within a folder. Any
// missing items are always created. When overwite is true, an existing
// document's entire contents are replaced with the backup values. Otherwise
// a pre-existing document's contents are left untouched. The import never
// deletes data that exists online but is absent from the backup.
//
// Errors are tracked per-document and do not inhibit uploading additional
// documents.
func Import(
	ctx scope.C,
	store database.Store,
	user users.Identity,
	cypher encrypt.Cypher,
	ee *sitecontent.ExportEverything,
	overwrite bool,
) Summary {
	var sum Summary

	existing, ferr := store.Folders().List(ctx, user)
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
			if err := store.Folders().Create(ctx, request); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("folder %q: %v", exportFolder.Name, err))
				continue
			}
			sum.FoldersCreated++
			folder = &sitecontent.Folder{Slug: slug, Label: exportFolder.Name}
			folders[slug] = folder
		}

		documents, derr := store.Documents().List(ctx, &sitecontent.ListDocumentsRequest{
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
				id, rerr := store.Documents().Resolve(ctx, &sitecontent.GetDocumentRequest{
					User:     user,
					Folder:   folder.Slug,
					Document: dslug,
				})
				if rerr != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, rerr))
					continue
				}
				if derr := store.Documents().Delete(ctx, &sitecontent.DeleteDocumentRequest{
					ID:   id,
					User: user,
				}); derr != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, derr))
					continue
				}
			}

			if err := createDocument(ctx, store, user, folder.Slug, exportDocument.Name, dslug); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
				continue
			}

			if exists {
				sum.DocumentsOverwritten++
			} else {
				sum.DocumentsCreated++
				docs.Insert(dslug)
			}

			sum.ValuesAdded += populate(ctx, store, user, folder.Slug, dslug, cypher, exportDocument, &sum)
		}
	}

	return sum
}

// createDocument inserts a fresh document row from a backup entry
func createDocument(
	ctx scope.C,
	store database.Store,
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
	_, err := store.Documents().Create(ctx, request)
	return err
}

// populate writes the fields of a single backup document into a document
func populate(
	ctx scope.C,
	store database.Store,
	user users.Identity,
	folderSlug string,
	documentSlug string,
	cypher encrypt.Cypher,
	exportDocument *sitecontent.ExportDocument,
	sum *Summary,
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
		if _, err := store.Documents().CreateWeblink(ctx, request); err != nil {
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
		if _, err := store.Documents().CreateUsername(ctx, request); err != nil {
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
		if _, err := store.Documents().CreatePassword(ctx, request); err != nil {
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
		if _, err := store.Documents().CreateKeyval(ctx, request); err != nil {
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
			} else if _, err := store.Documents().CreateNote(ctx, request); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("document %q: %v", exportDocument.Name, err))
			} else {
				added++
			}
		}
	}

	return added
}
