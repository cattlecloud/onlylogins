// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"fmt"
	"html/template"
	"net/http"

	"cattlecloud.net/go/forms"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/urlpath"
	"cattlecloud.net/go/webtools/htmx"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/database/records"
	"cattlecloud.net/onlylogins/pkg/sitecontent"
)

const (
	// docsLimitMin is the smallest allowed document limit for a plan.
	docsLimitMin = 1

	// docsLimitMax is the largest allowed document limit for a plan.
	docsLimitMax = 100_000
)

type modPlanContent struct {
	// Plan is the plan being edited.
	Plan *sitecontent.Plan

	// Updated is true when the page is loaded after a successful update.
	Updated bool
}

type modPlanHTTP struct {
	log   *ulog.Log
	store database.Store
	html  *template.Template
}

func (h *modPlanHTTP) Path() string {
	return "/moderate/plans/{plan}"
}

func (h *modPlanHTTP) Methods() []string {
	return []string{http.MethodGet, http.MethodPost}
}

func (h *modPlanHTTP) Consumer() consumer {
	return moderate
}

func (h *modPlanHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := scope.WithTTL(r.Context(), timeout)
	defer cancel()

	serve(
		ctx, h.log, w, r, methods{
			http.MethodGet:  h.get,
			http.MethodPost: h.post,
		},
	)
}

func (h *modPlanHTTP) get(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	plan, perr := h.store.Plans().Get(ctx, h.planID(r))
	if perr != nil {
		return abort(h.log, w, perr)
	}

	content := &modPlanContent{
		Plan:    plan,
		Updated: r.URL.Query().Get("updated") == "true",
	}

	if err := h.html.ExecuteTemplate(w, "layout", content); err != nil {
		h.log.E.Fmt("unable to render plan moderation page: %v", err)
	}

	return nil
}

func (h *modPlanHTTP) post(ctx scope.C, w http.ResponseWriter, r *http.Request) error {
	plan := h.planID(r)

	limit := h.docsLimit(r)

	if limit < docsLimitMin || limit > docsLimitMax {
		return problem(w, fmt.Errorf("docs limit must be between %d and %d", docsLimitMin, docsLimitMax))
	}

	if err := h.store.Plans().SetDocsLimit(ctx, plan, limit); err != nil {
		return abort(h.log, w, err)
	}

	// reload the edit page to show the updated value
	target := fmt.Sprintf("/moderate/plans/%d?updated=true", plan)
	return htmx.SetRedirect(w, target)
}

func (h *modPlanHTTP) planID(r *http.Request) records.PlansEnum {
	var plan records.PlansEnum
	urlpath.MustParse(r, urlpath.Schema{
		"plan": urlpath.Int(&plan),
	})
	return plan
}

// docsLimit extracts the document limit from the edit-plan form.
func (*modPlanHTTP) docsLimit(r *http.Request) int {
	var limit int
	forms.MustParse(r, forms.Schema{
		"docs_limit": forms.Int(&limit),
	})
	return limit
}
