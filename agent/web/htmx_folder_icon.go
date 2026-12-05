// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
	"cattlecloud.net/onlylogins/pkg/users"
)

type changeFolderIconHTMX struct {
	log   *ulog.Log
	store database.Store
}

func (h *changeFolderIconHTMX) Path() string {
	return "/internal/folder/icon/{folder}"
}

func (h *changeFolderIconHTMX) Methods() []string {
	return []string{http.MethodPost}
}

func (h *changeFolderIconHTMX) Consumer() consumer {
	return component
}

func (h *changeFolderIconHTMX) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodPost: h.post,
		},
	)
}

func (h *changeFolderIconHTMX) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	if !session.Active() {
		return htmx.SetRedirect(w, "/login")
	}

	request := h.fields(r, session.Identity())

	if err := request.Validate(); err != nil {
		return xproblem(w, err, "change-icon-error")
	}

	if cerr := h.store.Folders().ChangeIcon(ctx, request); cerr != nil {
		return abort(h.log, w, cerr)
	}

	// leave the picker in place; only the header icon is updated out-of-band
	_ = htmx.SetNoSwap(w)

	return htmx.Write(w,
		&htmx.Component{
			HTML:   `<img id="folder-head-icon" class="folder-head-icon" hx-swap-oob="true" src="/{{.}}" alt="" aria-hidden="true">`,
			Fields: format.Icon(request.Icon),
		},
	)
}

func (h *changeFolderIconHTMX) fields(r *http.Request, user users.Identity) *sitecontent.ChangeFolderIconRequest {
	var icon int
	forms.MustParse(r, forms.Schema{
		"icon": forms.Int(&icon),
	})
	return &sitecontent.ChangeFolderIconRequest{
		User: user,
		Slug: h.folder(r),
		Icon: sitecontent.Icon(icon),
	}
}

func (h *changeFolderIconHTMX) folder(r *http.Request) string {
	var folder string
	urlpath.MustParse(r, urlpath.Schema{
		"folder": urlpath.String(&folder),
	})
	return folder
}
