// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskAbout = failure.New(failure.Unprocessable, "task_about_invalid",
	"The item that this task was created from is not valid.")

// longestTitle is how much of the title of an error or an issue is kept with its task, in
// characters.
const longestTitle = 300

// CheckAbout refuses what a task cannot be for, and shortens its title. The texts come from
// another service, so its address can only be a web page.
func CheckAbout(about *store.About) *Refusal {
	if about == nil {
		return nil
	}
	if !names(about) || about.URL != "" && !production.IsWebPage(about.URL) {
		return &Refusal{Failure: failTaskAbout}
	}
	about.Title = sanitize.Truncate(about.Title, longestTitle)
	return nil
}

// parseAbout reads what a task is to be for from now on, which can be nothing.
func parseAbout(raw jsontext.Value) (*store.About, *Refusal) {
	var about *store.About
	if err := json.Unmarshal(raw, &about, jsonopt.Read); err != nil {
		return nil, &Refusal{Failure: failTaskAbout, Cause: err}
	}
	return about, CheckAbout(about)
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
