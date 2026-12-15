// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package version

import (
	"runtime"
	"testing"

	"github.com/shoenig/test/must"
)

func TestBuild(t *testing.T) {
	t.Parallel()

	info := Build()

	must.Eq(t, Version, info.Version)
	must.Eq(t, runtime.Version(), info.GoVersion)
	must.Eq(t, runtime.GOOS, info.OS)
	must.Eq(t, runtime.GOARCH, info.Architecture)
}

func TestUserAgent(t *testing.T) {
	t.Parallel()

	ua := UserAgent()
	must.StrHasPrefix(t, "ONLYLOGINS/dirty", ua)
	must.StrContains(t, ua, "+https://onlylogins.net")
}
