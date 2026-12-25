// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/pkg/loopback"
	"latere.ai/x/wallfacer/internal/signin"
)

// A signIn is how people sign in to this server, as it is configured.
type signIn struct {
	services []signin.Service
	address  string // of this server, as people reach it; empty when not known
}

func (s signIn) offered() bool { return len(s.services) > 0 }

// readSignIn reads WALLFACER_URL and WALLFACER_SIGNIN…. It is an error when they
// do not fit together, but not when nothing is there.
func readSignIn(lookup func(string) string) (s signIn, err error) {
	if address := strings.TrimSpace(lookup("WALLFACER_URL")); address != "" {
		if s.address, err = joining.ServerAddress(address); err != nil {
			return signIn{}, fmt.Errorf("WALLFACER_URL: %w", err)
		}
	}
	if s.services, err = signin.Services(lookup, s.address); err != nil {
		return signIn{}, err
	}
	if s.offered() && s.address == "" {
		return signIn{}, errors.New("WALLFACER_URL is not set, but WALLFACER_SIGNIN is; " +
			"a sign-in service sends people back to the address of this server, such as https://wallfacer.example.com")
	}
	return s, nil
}

// warn says when a sign-in can be read on its way.
func (s signIn) warn(ctx context.Context, log *slog.Logger) {
	u, err := url.Parse(s.address)
	if err == nil && u.Scheme == "http" && !loopback.Host(u.Hostname()) {
		log.WarnContext(ctx, "WALLFACER_URL does not begin with https://, so whoever is between a browser and this server can take over a sign-in", "address", s.address)
	}
}
