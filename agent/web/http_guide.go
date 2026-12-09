// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"html/template"
	"net/http"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/middles"
	"cattlecloud.net/go/webtools/middles/identity"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/web/pages"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/format"
	"cattlecloud.net/onlylogins/pkg/users"
)

type guideHTTP struct {
	log         *ulog.Log
	environment runtime.Environment
	store       database.Store
	guides      map[string]*template.Template
}

func (h *guideHTTP) Path() string {
	return "/guides/{name}"
}

func (h *guideHTTP) Methods() []string {
	return []string{http.MethodGet}
}

func (h *guideHTTP) Metric() string {
	return "guide"
}

func (h *guideHTTP) Consumer() consumer {
	return normal
}

func (h *guideHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet: h.get,
		},
	)
}

func (h *guideHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	session := middles.GetSession[users.Identity](r)

	name := h.name(r)
	html, ok := h.guides[name]
	if !ok {
		return lost(h.log, w, r)
	}

	profile, perr := getUserProfile(ctx, h.store.Users(), session)
	if perr != nil {
		return perr
	}

	head := &pages.Head{
		Title:       format.PageTitle(h.title(name)),
		Styles:      []string{"guides.css"},
		Canonical:   h.environment.Canonical("/guides/%s", name),
		Description: h.description(name),
		Profile:     profile,
	}

	middle := struct{}{}

	return pages.New[identity.UserSession[users.Identity]](html, head, middle).Execute(w, session)
}

func (h *guideHTTP) name(r *http.Request) string {
	var name string
	urlpath.MustParse(r, urlpath.Schema{
		"name": urlpath.String(&name),
	})
	return name
}

func (h *guideHTTP) title(name string) string {
	switch name {
	case "preparation":
		return "Preparation"
	case "setup":
		return "Setup"
	case "ubuntu":
		return "Ubuntu"
	case "operation":
		return "Operation"
	default:
		return "Guide"
	}
}

func (h *guideHTTP) description(name string) string {
	switch name {
	case "preparation":
		return format.PageDescription("Choose suitable hardware and an operating system to run your own self-hosted OnlyLogins instance.")
	case "setup":
		return format.PageDescription("Install and configure your own self-hosted OnlyLogins instance.")
	case "ubuntu":
		return format.PageDescription("Install and configure OnlyLogins on Ubuntu using the Debian package.")
	case "operation":
		return format.PageDescription("Run and maintain your own self-hosted OnlyLogins instance.")
	default:
		return format.PageDescription("Self-hosting guide for OnlyLogins.")
	}
}
