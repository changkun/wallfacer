// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/issues"
)

// labelled is the issue 12 with the label "Agent" and one comment before it. Mara may write to
// the repository, Tess may only set labels in it, and Bob, who wrote the issue, may do neither.
func labelled(t *testing.T) (c github.Tracker, issue map[string]any) {
	gh := githubtest.New(t)
	for login, permission := range map[string]string{"mara": "write", "tess": "read", "bob": "read"} {
		gh.Handle("GET /api/v3/repos/octo/tally/collaborators/"+login+"/permission", func(w http.ResponseWriter, _ *http.Request) {
			httpjson.Write(w, http.StatusOK, map[string]string{"permission": permission})
		})
	}
	issue = map[string]any{
		"title": "The wrong week", "url": "u12", "body": "It has the wrong week.", "authorAssociation": "NONE", "author": by("bob"), "createdAt": at(1),
		"comments": nodes(comment("carl", "NONE", 2)), "timelineItems": nodes(labels("mara", "User", 3)),
	}
	gh.Graph(func(_, query string, vars map[string]any) any {
		if asked, _ := vars["labels"].([]any); vars["number"] == nil && len(asked) == 1 && asked[0] == "agent" {
			return ofRepository(map[string]any{"issues": nodes(map[string]any{"number": 12, "assignees": nodes(by("anna"))})})
		}
		if strings.Contains(query, "labels(first") && vars["name"] == "tally" {
			return ofRepository(map[string]any{"labels": nodes(map[string]any{"name": "Agentless"}, map[string]any{"name": "Agent"})})
		}
		if vars["number"] == 12.0 {
			return ofRepository(map[string]any{"issue": issue})
		}
		return ofRepository(nil)
	})
	return github.Tracker{Connection: open(gh, gh.Connected("octo"))}, issue
}

// at is a time on a day in December.
func at(day int) string { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC).Format(time.RFC3339) }

func comment(login, association string, day int) map[string]any {
	return map[string]any{"body": "By " + login, "authorAssociation": association, "author": by(login), "createdAt": at(day)}
}

func actor(login, kind string) map[string]any {
	return map[string]any{"login": login, "__typename": kind}
}

func labels(login, kind string, day int) map[string]any {
	return map[string]any{"__typename": "LabeledEvent", "label": map[string]any{"name": "Agent"}, "actor": actor(login, kind), "createdAt": at(day)}
}

func renames(login string, day int) map[string]any {
	return map[string]any{"__typename": "RenamedTitleEvent", "actor": actor(login, "User"), "createdAt": at(day)}
}

func TestIssuesWithALabel(t *testing.T) {
	c, _ := labelled(t)
	if found, err := c.Labelled(t.Context(), "octo/tally", "agent"); err != nil || len(found) != 1 || found[0].Ref != twelve || !found[0].Assigned || found[0].Mine {
		t.Errorf("the issues are %+v, %v", found, err)
	}
	for label, want := range map[string]bool{"AGENT": true, "Age": false} {
		if has, err := c.HasLabel(t.Context(), label, "octo/gone", "octo/tally"); has != want || want && err != nil {
			t.Errorf("%q is there: %v, %v; want %v", label, has, err, want)
		}
	}
}

func TestWhoStandsForAnIssue(t *testing.T) {
	const all = "bob: It has the wrong week., carl: By carl"
	for name, test := range map[string]struct {
		change func(issue map[string]any)
		want   string // who has written what, "" when nobody stands for it
	}{
		"somebody who may write":           {func(map[string]any) {}, all},
		"somebody who may only set labels": {func(i map[string]any) { i["timelineItems"] = nodes(labels("tess", "User", 3)) }, ""},
		"the author, by a template":        {func(i map[string]any) { i["timelineItems"] = nodes(labels("bob", "User", 1)) }, ""},
		"a program":                        {func(i map[string]any) { i["timelineItems"] = nodes(labels("mara", "Bot", 3)) }, ""},
		"the last who set it": {func(i map[string]any) {
			i["timelineItems"] = nodes(labels("mara", "User", 3), labels("bob", "User", 4))
		}, ""},
		"nobody who is known":               {func(i map[string]any) { i["timelineItems"] = nodes() }, ""},
		"changed before":                    {func(i map[string]any) { i["lastEditedAt"], i["editor"] = at(2), by("bob") }, all},
		"changed after":                     {func(i map[string]any) { i["lastEditedAt"], i["editor"] = at(4), by("bob") }, ""},
		"changed after by somebody who may": {func(i map[string]any) { i["lastEditedAt"], i["editor"] = at(4), by("mara") }, all},
		"renamed after":                     {func(i map[string]any) { i["timelineItems"] = nodes(labels("mara", "User", 3), renames("bob", 4)) }, ""},
		"renamed after by somebody who may": {func(i map[string]any) { i["timelineItems"] = nodes(labels("mara", "User", 3), renames("mara", 4)) }, all},
		"changed by a member, whose issue it is": {func(i map[string]any) {
			i["authorAssociation"], i["lastEditedAt"], i["editor"] = "MEMBER", at(4), by("bob")
		}, all},
		"comments after": {func(i map[string]any) {
			changed := comment("dana", "NONE", 2)
			changed["lastEditedAt"] = at(5)
			i["comments"] = nodes(comment("carl", "NONE", 2), changed, comment("eve", "NONE", 4), comment("anna", "MEMBER", 5))
		}, all + ", anna: By anna"},
	} {
		t.Run(name, func(t *testing.T) {
			c, issue := labelled(t)
			test.change(issue)
			asked, err := c.ReadLabelled(t.Context(), twelve, "agent")
			if err != nil {
				t.Fatal(err)
			}
			text, _ := asked.Vouched()
			if got := said(text); got != test.want {
				t.Errorf("it says %q, want %q", got, test.want)
			}
		})
	}
}

// said is who has written what in an issue.
func said(text issues.Text) string {
	var all []string
	for _, p := range text.Posts {
		all = append(all, p.Author+": "+p.Text)
	}
	return strings.Join(all, ", ")
}
