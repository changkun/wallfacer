// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fileStore returns a store over dir.
func fileStore(t *testing.T, dir string) *FileStore {
	t.Helper()
	s, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	return s
}

// credentialFile stores a token for p and returns the one file that holds it.
func credentialFile(ctx context.Context, t *testing.T, s *FileStore, p Principal) string {
	t.Helper()
	if err := s.Save(ctx, p, &Token{AccessToken: "x"}); err != nil {
		t.Fatalf("save a token: %v", err)
	}
	files, err := os.ReadDir(s.Dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("files of the store = %v, %v; want one", files, err)
	}
	return filepath.Join(s.Dir, files[0].Name())
}

// blockCredential puts a non-empty directory where the credential file of p
// belongs, so the file can be neither read, replaced nor removed.
func blockCredential(ctx context.Context, t *testing.T, s *FileStore, p Principal) {
	t.Helper()
	file := credentialFile(ctx, t, s, p)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(file, "occupied"), 0o755); err != nil {
		t.Fatalf("block the credential path: %v", err)
	}
}

func wantErrorContaining(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want one containing %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to contain %q", err, want)
	}
}

func TestGitHub_FileStoreSaveNamesTheStepThatFailed(t *testing.T) {
	ctx, p := t.Context(), Principal{OrgID: "o", Sub: "u"}

	t.Run("the directory cannot be created", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		err := fileStore(t, filepath.Join(file, "github")).Save(ctx, p, &Token{AccessToken: "x"})
		wantErrorContaining(t, err, "create token dir")
	})

	t.Run("the directory is read-only", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("directory permissions do not stop this user")
		}
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		err := fileStore(t, dir).Save(ctx, p, &Token{AccessToken: "x"})
		wantErrorContaining(t, err, "create temp token")
	})

	t.Run("the credential cannot be replaced", func(t *testing.T) {
		s := fileStore(t, t.TempDir())
		blockCredential(ctx, t, s, p)
		err := s.Save(ctx, p, &Token{AccessToken: "x"})
		wantErrorContaining(t, err, "persist token")
		// The secret was already written to a temporary file; it must not stay.
		left, readErr := os.ReadDir(s.Dir)
		if readErr != nil || len(left) != 1 || !left[0].IsDir() {
			t.Errorf("store after a failed save = %v (%v), want only what blocked it", left, readErr)
		}
	})
}

// TestGitHub_FileStoreLoadTellsUnreadableFromAbsent holds that a credential
// which exists but cannot be used is an error, never "no token stored".
func TestGitHub_FileStoreLoadTellsUnreadableFromAbsent(t *testing.T) {
	ctx, p := t.Context(), Principal{OrgID: "o", Sub: "u"}

	blocked := fileStore(t, t.TempDir())
	blockCredential(ctx, t, blocked, p)
	tok, err := blocked.Load(ctx, p)
	wantErrorContaining(t, err, "read token")
	if tok != nil {
		t.Errorf("token = %+v beside an error", tok)
	}

	corrupt := fileStore(t, t.TempDir())
	if err := os.WriteFile(credentialFile(ctx, t, corrupt, p), []byte(`{"access_token":`), 0o600); err != nil {
		t.Fatal(err)
	}
	tok, err = corrupt.Load(ctx, p)
	wantErrorContaining(t, err, "unmarshal token")
	if tok != nil {
		t.Errorf("token = %+v beside an error", tok)
	}
}

func TestGitHub_FileStoreClearReportsACredentialThatStays(t *testing.T) {
	s, p := fileStore(t, t.TempDir()), Principal{OrgID: "o", Sub: "u"}
	blockCredential(t.Context(), t, s, p)
	wantErrorContaining(t, s.Clear(t.Context(), p), "clear token")
}

// TestGitHub_ProviderReportsStoreFailures holds that a broken store is an
// error of its own and not a prompt to connect again, and that a token which
// could not be stored is not handed out.
func TestGitHub_ProviderReportsStoreFailures(t *testing.T) {
	ctx, p := t.Context(), Principal{Sub: "u"}

	unreadable := fileStore(t, t.TempDir())
	blockCredential(ctx, t, unreadable, p)
	broker := &fakeBroker{tok: liveToken()}
	_, err := (&Provider{Store: unreadable, Broker: broker}).Get(ctx, p)
	wantErrorContaining(t, err, "load stored token")
	if broker.calls != 0 {
		t.Errorf("broker called %d times after the store failed, want 0", broker.calls)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	unwritable := &saveFailsStore{fileStore(t, filepath.Join(file, "github"))}
	tok, err := (&Provider{Store: unwritable, Broker: &fakeBroker{tok: liveToken()}}).Get(ctx, p)
	wantErrorContaining(t, err, "persist refreshed token")
	if tok != nil {
		t.Errorf("token = %+v beside an error", tok)
	}
}

// saveFailsStore holds no token and cannot save one: its directory lies below
// a regular file. Load is answered here because reading below a file is "not
// found" on some systems and an error on others.
type saveFailsStore struct{ *FileStore }

func (saveFailsStore) Load(context.Context, Principal) (*Token, error) { return nil, nil }
