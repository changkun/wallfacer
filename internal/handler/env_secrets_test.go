// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/envconfig"
)

// It runs before the tests that run side by side, because they all have the same keyring.
func TestEnvKeyringSettingsAndTestIsolation(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	h, path := newTestHandlerWithEnv(t)
	put := httptest.NewRecorder()
	h.api.UpdateEnvConfig(put, httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(`{"secret_store":"keyring","api_key":"provider-secret-value"}`)))
	if put.Code != 204 {
		t.Fatalf("save: %d %s", put.Code, put.Body.String())
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "provider-secret-value") {
		t.Fatal("API left provider credential in plaintext")
	}
	get := httptest.NewRecorder()
	h.api.GetEnvConfig(get, httptest.NewRequest(http.MethodGet, "/api/env", nil))
	if get.Code != 200 || !strings.Contains(get.Body.String(), `"secret_store":"keyring"`) || strings.Contains(get.Body.String(), "provider-secret-value") {
		t.Fatalf("get did not return masked keyring config: %d", get.Code)
	}
	token := "temporary-secret"
	temporary, err := h.SettingsWith(&core.AccountToTest{APIKey: &token})
	if err != nil {
		t.Fatal(err)
	}
	defer envconfig.RemoveTestFile(temporary)
	cfg, err := envconfig.Parse(temporary)
	if err != nil || cfg.APIKey != token {
		t.Fatal("test credentials not applied")
	}
	cfg, err = envconfig.Parse(path)
	if err != nil || cfg.APIKey != "provider-secret-value" {
		t.Fatal("test modified saved credentials")
	}
	put = httptest.NewRecorder()
	h.api.UpdateEnvConfig(put, httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(`{"oauth_token":"oauth-secret"}`)))
	if put.Code != 204 {
		t.Fatalf("save the token: %d %s", put.Code, put.Body.String())
	}
	cfg, err = envconfig.Parse(path)
	if err != nil || cfg.OAuthToken != "oauth-secret" || cfg.APIKey != "provider-secret-value" {
		t.Fatal("the token did not preserve provider storage")
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), "oauth-secret") {
		t.Fatal("the token is in the file as it is")
	}
	keyring.MockInitWithError(errors.New("locked"))
	failed := httptest.NewRecorder()
	h.api.GetEnvConfig(failed, httptest.NewRequest(http.MethodGet, "/api/env", nil))
	if failed.Code != 500 {
		t.Fatal("locked keyring should be a visible failure")
	}
}

// A field of a secret is empty while the secret is set, so that saving the others leaves it.
func TestASecretIsRemovedByItsName(t *testing.T) {
	t.Parallel()
	h, path := newTestHandlerWithEnv(t)
	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.api.UpdateEnvConfig(w, httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(body)))
		return w
	}
	saved := func() (keys [5]string) {
		is, err := envconfig.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		return [5]string{is.OAuthToken, is.APIKey, is.OpenAIAPIKey, is.XAIAPIKey, is.LatereAPIKey}
	}
	if w := put(`{"oauth_token":"a","api_key":"b","openai_api_key":"c","xai_api_key":"d","latere_api_key":"e"}`); w.Code != http.StatusNoContent {
		t.Fatalf("save = %d %s", w.Code, w.Body)
	}
	if put(`{"api_key":""}`); saved() != [5]string{"a", "b", "c", "d", "e"} {
		t.Errorf("after an empty field = %q", saved())
	}
	for i, name := range []string{"oauth_token", "api_key", "openai_api_key", "xai_api_key", "latere_api_key"} {
		if w := put(`{"remove":["` + name + `"]}`); w.Code != http.StatusNoContent || saved()[i] != "" {
			t.Errorf("remove %s = %d %s, %q", name, w.Code, w.Body, saved())
		}
		if i < 4 && saved()[4] != "e" {
			t.Errorf("removing %s took another one away: %q", name, saved())
		}
	}
	wantResponse(t, put(`{"remove":["base_url"]}`), http.StatusUnprocessableEntity, "settings_remove_unknown")
}

func TestEnvRejectsUnknownSecretStore(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	w := httptest.NewRecorder()
	h.api.UpdateEnvConfig(w, httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(`{"secret_store":"invalid"}`)))
	if w.Code != 422 {
		t.Fatalf("status = %d", w.Code)
	}
}
