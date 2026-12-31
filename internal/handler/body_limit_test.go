// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/constants"
)

// oversizedBody creates a JSON reader with a single field whose value is a
// string of the given size, used to trigger MaxBytesReader 413 responses.
func oversizedBody(fieldName string, size int) io.Reader {
	padding := strings.Repeat("a", size)
	return strings.NewReader(`{"` + fieldName + `":"` + padding + `"}`)
}

// TestCreateTask_BodyTooLarge verifies that CreateTask returns 413 when the
// request body exceeds the default body size limit.
func TestCreateTask_BodyTooLarge(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/tasks", oversizedBody("prompt", 2<<20))
	r.Body = http.MaxBytesReader(w, r.Body, constants.BodyLimitDefault)

	h.CreateTask(w, r)

	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), `"body_too_large"`) {
		t.Fatalf("answer = %d %s, want 413 body_too_large", w.Code, w.Body.String())
	}
}

func TestUpdateEnvConfig_BodyTooLarge(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/api/env", oversizedBody("oauth_token", int(constants.BodyLimitDefault)+100))
	r.Body = http.MaxBytesReader(w, r.Body, constants.BodyLimitDefault)

	h.api.UpdateEnvConfig(w, r)

	wantResponse(t, w, http.StatusRequestEntityTooLarge, `"code":"body_too_large"`)
}
