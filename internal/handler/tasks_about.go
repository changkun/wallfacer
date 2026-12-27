// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"regexp"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskAbout = newFailure(http.StatusUnprocessableEntity, "task_about_invalid",
	"The task does not say what it is for in a way that Wallfacer can find it again.")

// longestTitle is how much of the title of an error or an issue is kept with its task, in
// characters.
const longestTitle = 300

// checkAbout refuses what a task cannot be for, and shortens its title. The texts come from
// another service, so its address can only be a web page.
func checkAbout(about *store.About) *refusal {
	if about == nil {
		return nil
	}
	if !names(about) || about.URL != "" && !production.IsWebPage(about.URL) {
		return &refusal{failure: failTaskAbout}
	}
	about.Title = sanitize.Truncate(about.Title, longestTitle)
	return nil
}

// parseAbout reads what a task is to be for from now on, which can be nothing.
func parseAbout(raw jsontext.Value) (*store.About, *refusal) {
	var about *store.About
	if err := json.Unmarshal(raw, &about, jsonopt.Read); err != nil {
		return nil, &refusal{failure: failTaskAbout, cause: err}
	}
	return about, checkAbout(about)
}

// The repository and the number of an issue on GitHub get into the message of a commit.
var (
	repositoryName = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	issueNumber    = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
)

// names reports whether what a task is for can be found again.
func names(about *store.About) bool {
	switch about.Kind {
	case store.AboutError:
		return about.Source != "" && about.ID != "" && !about.Closes && about.Tracker == ""
	case store.AboutIssue:
		return namesIssue(about)
	}
	return false
}

func namesIssue(about *store.About) bool {
	switch about.KeptIn() {
	case store.TrackerGitHub:
		return repositoryName.MatchString(about.Source) && issueNumber.MatchString(about.ID)
	case store.TrackerLinear:
		ref, ok := linear.Named(about.ID)
		return ok && ref == issues.Ref{Source: about.Source, ID: about.ID}
	}
	return false
}
