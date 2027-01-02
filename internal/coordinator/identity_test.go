// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator_test

import (
	"testing"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/place/computer"
)

func TestRepoKey(t *testing.T) {
	folder := t.TempDir()
	repo := computer.New().Repository(folder)
	if got := coordinator.RepoKey(repo); got != "" {
		t.Errorf("a folder outside a repository has the key %q", got)
	}
	git := func(args ...string) {
		t.Helper()
		if err := cmdexec.Git(folder, args...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	if got := coordinator.RepoKey(repo); got != "" {
		t.Errorf("a repository without an origin has the key %q", got)
	}
	git("remote", "add", "origin", "git@github.com:acme/widgets.git")
	if got, want := coordinator.RepoKey(repo), "github.com/acme/widgets"; got != want {
		t.Errorf("RepoKey = %q, want %q", got, want)
	}
}

func TestNormalizeRemoteURL(t *testing.T) {
	// The three transports for one repo must converge to one key (the spec's
	// connection-and-presence test plan).
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"scp", "git@github.com:latere-ai/wallfacer.git", "github.com/latere-ai/wallfacer"},
		{"https", "https://github.com/latere-ai/wallfacer", "github.com/latere-ai/wallfacer"},
		{"https-dotgit", "https://github.com/latere-ai/wallfacer.git", "github.com/latere-ai/wallfacer"},
		{"ssh-url", "ssh://git@github.com/latere-ai/wallfacer.git", "github.com/latere-ai/wallfacer"},
		{"https-creds", "https://user:token@github.com/latere-ai/wallfacer.git", "github.com/latere-ai/wallfacer"},
		{"https-port", "https://github.com:443/latere-ai/wallfacer.git", "github.com/latere-ai/wallfacer"},
		{"host-uppercase", "https://GitHub.com/latere-ai/wallfacer", "github.com/latere-ai/wallfacer"},
		{"trailing-slash", "https://github.com/latere-ai/wallfacer/", "github.com/latere-ai/wallfacer"},
		{"whitespace", "  git@github.com:latere-ai/wallfacer.git\n", "github.com/latere-ai/wallfacer"},
		{"self-hosted-port", "ssh://git@git.example.com:2222/team/repo.git", "git.example.com/team/repo"},
		{"empty", "", ""},
		{"bare-path", "/local/only/path", ""},
		{"no-path", "https://github.com", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := coordinator.NormalizeRemoteURL(c.in); got != c.want {
				t.Fatalf("NormalizeRemoteURL(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
