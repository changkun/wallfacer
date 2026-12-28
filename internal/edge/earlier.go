// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/migrate"
)

// Convert brings what is stored at a place into the present form, unless a Wallfacer uses
// it that listens on addr.
func Convert(ctx context.Context, p backup.Place, addr string) error {
	due, err := migrate.Due(p)
	if err != nil || !due {
		return err
	}
	if IsServed(ctx, p, addr) {
		return fmt.Errorf("%s: %w", p.Config, migrate.ErrInUse)
	}
	return migrate.Run(p)
}

// IsServed reports whether a Wallfacer that listens on addr uses a place, which is so when it
// takes the key from there. Up to version 0.8 a server holds no lock on its folder, and one
// that listens elsewhere is not noticed.
func IsServed(ctx context.Context, p backup.Place, addr string) bool {
	settings, _ := envconfig.Parse(p.EnvFile)                      // one that cannot be read ends the start itself
	key := cmp.Or(settings.ServerAPIKey, generatedKeyIn(p.Config)) // the variable is for clients alone
	_, number, _ := net.SplitHostPort(addr)
	port, err := strconv.Atoi(number)
	if err != nil || port == 0 || key == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, browserURL(addr, port)+"/api/config", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := otel.HTTPClient().Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close() // only the status counts
	return resp.StatusCode == http.StatusOK
}
