// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"net/url"
	"strings"
)

// PublicURL is the address of the GitHub that everybody uses.
const PublicURL = "https://github.com"

// An App is the GitHub App through which wallfacer acts for a person, and the
// GitHub on which it is registered.
//
//ts:export GitHubApp
type App struct {
	// URL is the address of a GitHub Enterprise Server, and empty for github.com.
	URL string `json:"url"`
	// ClientID names the app. It is not a secret.
	ClientID string `json:"client_id"`
	// Name is the app's name in the address of its page, such as "wallfacer". It
	// is needed only for the page on which a person chooses repositories.
	Name string `json:"name"`
}

// Public is the app for everybody on github.com. It has no client ID until it is
// registered there, and until then each installation names an app of its own.
var Public = App{Name: "wallfacer"}

func (a App) url() string {
	if a.URL == "" {
		return PublicURL
	}
	return strings.TrimRight(a.URL, "/")
}

// api returns the address of path in the REST API.
func (a App) api(path string) string {
	switch base, host := a.url(), a.host(); {
	case base == PublicURL:
		return "https://api.github.com" + path
	case strings.HasSuffix(host, ".ghe.com"):
		return "https://api." + host + path
	default:
		return base + "/api/v3" + path
	}
}

// graph returns the address of the GraphQL API.
func (a App) graph() string {
	switch base, host := a.url(), a.host(); {
	case base == PublicURL:
		return "https://api.github.com/graphql"
	case strings.HasSuffix(host, ".ghe.com"):
		return "https://api." + host + "/graphql"
	default:
		return base + "/api/graphql"
	}
}

// host is the name of the machine in the address of a repository.
func (a App) host() string {
	u, err := url.Parse(a.url())
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// page is the address of a repository for a person.
func (a App) page(repo Repo) string {
	return a.url() + "/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name)
}

// installPage is where a person chooses the repositories that the app may reach.
func (a App) installPage() string {
	if a.Name == "" {
		return a.url() + "/settings/installations"
	}
	return a.url() + "/apps/" + url.PathEscape(a.Name) + "/installations/new"
}

// forgetPage is where a person ends the connection on the side of GitHub.
func (a App) forgetPage() string { return a.url() + "/settings/apps/authorizations" }
