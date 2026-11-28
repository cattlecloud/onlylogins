// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"cattlecloud.net/go/ulog"
	"github.com/shoenig/test/must"
)

// socketPath returns a short socket path suitable for unix sockets on any
// platform (unix socket paths are limited to 104 bytes on macOS).
func socketPath(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	if len(path) > 100 {
		t.Skip("temporary directory path is too long for a unix socket")
	}
	return path
}

// testApplication returns an Application with enough state to exercise the
// listener helpers (only the log is used).
func testApplication() *Application {
	return &Application{log: ulog.New("test")}
}

func TestUnixListener_CreatesSocket(t *testing.T) {
	t.Parallel()

	path := socketPath(t)
	listener, err := testApplication().unixListener(t.Context(), path)
	must.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	info, err := os.Stat(path)
	must.NoError(t, err)
	must.Eq(t, os.FileMode(0o660), info.Mode().Perm())
}

func TestUnixListener_ReplacesStaleSocket(t *testing.T) {
	t.Parallel()

	path := socketPath(t)

	// leave behind a stale socket from a previous run
	var lc net.ListenConfig
	stale, err := lc.Listen(t.Context(), "unix", path)
	must.NoError(t, err)
	must.NoError(t, stale.Close())

	listener, err := testApplication().unixListener(t.Context(), path)
	must.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	info, err := os.Stat(path)
	must.NoError(t, err)
	must.True(t, info.Mode()&os.ModeSocket != 0)
}

func TestUnixListener_RefusesRegularFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "file")
	must.NoError(t, os.WriteFile(path, nil, 0o600))

	listener, err := testApplication().unixListener(t.Context(), path)
	must.Nil(t, listener)
	must.ErrorContains(t, err, "non-socket file")
}
