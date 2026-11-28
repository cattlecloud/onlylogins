// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package web

import (
	"fmt"
	"net"
	"net/http"
	"os"

	"cattlecloud.net/go/scope"
)

type listen struct {
	listener net.Listener
	socket   string
}

func (a *Application) listen(ctx scope.C, s *http.Server) (*listen, error) {
	switch {
	case a.config.Socket != "":
		listener, err := a.unixListener(ctx, a.config.Socket)
		if err != nil {
			return nil, err
		}
		return &listen{
			listener: listener,
			socket:   a.config.Socket,
		}, nil
	default:
		listener, err := a.tcpListener(ctx, s)
		if err != nil {
			return nil, err
		}
		return &listen{
			listener: listener,
		}, nil
	}
}

func (l *listen) Close() error {
	if l == nil {
		return nil
	}
	if l.listener != nil {
		_ = l.listener.Close()
	}
	if l.socket != "" {
		_ = os.Remove(l.socket)
	}
	return nil
}

// unixListener opens a unix socket at path, removing any stale socket left
// behind by a previous unclean shutdown, and restricts access with mode 0660.
func (a *Application) unixListener(ctx scope.C, path string) (net.Listener, error) {
	// remove a stale socket file from a previous run
	if info, err := os.Stat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("refusing to remove non-socket file at %s", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("unable to remove stale socket: %w", err)
		}
	}

	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "unix", path)
	if err != nil {
		return nil, err
	}

	// restrict access to the socket file via owner + group permissions
	if err := os.Chmod(path, 0o660); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("unable to chmod socket: %w", err)
	}

	a.log.I.Fmt("http listening on unix socket %s", path)
	return listener, nil
}

func (a *Application) tcpListener(ctx scope.C, server *http.Server) (net.Listener, error) {
	server.Addr = fmt.Sprintf("%s:%d", a.config.Address, a.config.Port)

	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return nil, fmt.Errorf("unable to listen on %s: %w", server.Addr, err)
	}
	a.log.I.Fmt("http listening on %s", server.Addr)
	return listener, nil
}
