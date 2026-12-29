// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/store"
)

// The history of a task names who caused what is in it, and a message who wrote it. It is the
// same for what the store records by itself.
func TestHistory_NamesWhoCausedIt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		caller    *auth.Identity
		who, kind string
	}{
		"a person":  {&auth.Identity{Sub: "ada"}, "ada", "user"},
		"a service": {&auth.Identity{Sub: "nightly", Service: true}, "nightly", "service"},
		"nobody":    {nil, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			if tc.caller != nil {
				a.signIn(t, tc.caller.Sub, "")
				a.user = tc.caller
			}
			told, over := a.seed(t, store.TaskStatusWaiting, "sess-1"), a.seed(t, store.TaskStatusWaiting, "sess-2")
			wantReply(t, a.post(told, "/feedback", `{"message":"use a map"}`), http.StatusOK, "")
			wantReply(t, a.patch(over, `{"status":"cancelled"}`), http.StatusOK, "")
			for _, id := range []uuid.UUID{told, over} {
				events, err := a.s.GetEvents(context.Background(), id)
				must(t, err)
				i := slices.IndexFunc(events, func(e store.TaskEvent) bool { return e.EventType == store.EventTypeStateChange })
				if i < 0 || events[i].ActorSub != tc.who || events[i].ActorType != tc.kind {
					t.Errorf("the change was not caused by the %s %q: %+v", tc.kind, tc.who, events)
				}
			}
			if inbox := a.task(t, told).Inbox; len(inbox) != 1 || inbox[0].From.Person != tc.who {
				t.Errorf("the message is %+v", inbox)
			}
		})
	}
}
