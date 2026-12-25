// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http/httptest"
	"testing"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func decodeFailure(t *testing.T, w *httptest.ResponseRecorder) httpjson.Error {
	t.Helper()
	var env httpjson.ErrorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env, jsonopt.Read); err != nil {
		t.Fatalf("the answer is no error envelope: %v\n%s", err, w.Body)
	}
	return env.Error
}
