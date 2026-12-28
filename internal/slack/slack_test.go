// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package slack_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/slack"
	"latere.ai/x/wallfacer/internal/slack/slacktest"
)

// kept is where a connection is kept. broken is the error of each change.
type kept struct {
	value          string
	unread, broken error
}

func (k *kept) Load() (string, error) { return k.value, k.unread }

func (k *kept) Save(value string) error {
	if k.broken == nil {
		k.value = value
	}
	return k.broken
}

func (k *kept) Delete() error {
	if k.broken == nil {
		k.value = ""
	}
	return k.broken
}

// connected returns a connection to a new server, which has taken no message yet.
func connected(t *testing.T) (*slack.Connection, *slacktest.Server, *kept) {
	t.Helper()
	there, keep := slacktest.New(t), &kept{}
	c := slack.NewConnection([]string{there.URL}, keep)
	if _, err := c.Connect(t.Context(), there.Address); err != nil {
		t.Fatal(err)
	}
	there.Taken()
	return c, there, keep
}

func wantStatus(t *testing.T, c *slack.Connection, want slack.Status) {
	t.Helper()
	if got, err := c.Status(); err != nil || got != want {
		t.Errorf("status = %+v, %v, want %+v", got, err, want)
	}
}

func TestConnect_SaysAtOnceWhereMessagesArrive(t *testing.T) {
	there, keep := slacktest.New(t), &kept{}
	c := slack.NewConnection([]string{there.URL}, keep)
	wantStatus(t, c, slack.Status{})
	if err := c.Send(t.Context(), []notice.Notice{{Title: "Too early"}}, nil); !errors.Is(err, notice.ErrNowhere) {
		t.Errorf("without a connection: %v, want ErrNowhere", err)
	}
	if _, err := c.Connect(t.Context(), there.Address); err != nil {
		t.Fatal(err)
	}
	if got := there.Taken(); len(got) != 1 || !strings.HasPrefix(got[0].Text, "Wallfacer is connected") {
		t.Errorf("Slack got %+v, want one message that says so", got)
	}
	wantStatus(t, c, slack.Status{Connected: true})
	// It is still there after a restart.
	wantStatus(t, slack.NewConnection([]string{there.URL}, keep), slack.Status{Connected: true})
	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, c, slack.Status{})
	if keep.value != "" {
		t.Error("the address is still kept")
	}
}

// TestConnect_SendsOnlyToSlack holds that nothing is sent to a server that is not one of
// Slack, whatever a person enters or is told to.
func TestConnect_SendsOnlyToSlack(t *testing.T) {
	there, other := slacktest.New(t), slacktest.New(t)
	c := slack.NewConnection([]string{there.URL}, &kept{})
	secret := strings.TrimPrefix(there.Address, there.URL)
	for _, address := range []string{
		"", "hooks", "://", other.Address, strings.Replace(there.Address, "http://", "https://", 1), there.URL + "/api/other",
		strings.Replace(there.Address, "http://", "http://me@", 1), there.Address + "?to=" + other.URL, there.Address + "#x", secret,
		there.URL + ".example.com" + secret,
	} {
		if _, err := c.Connect(t.Context(), address); !errors.Is(err, slack.ErrAddress) {
			t.Errorf("%q: %v, want ErrAddress", address, err)
		}
	}
	if got := append(there.Taken(), other.Taken()...); len(got) > 0 {
		t.Errorf("sent %+v, want nothing", got)
	}
	wantStatus(t, c, slack.Status{})
}

// TestSend_ShowsWhatOthersWroteAsItIs holds that the title of an event mentions nobody and
// makes no link.
func TestSend_ShowsWhatOthersWroteAsItIs(t *testing.T) {
	c, there, _ := connected(t)
	err := c.Send(t.Context(), []notice.Notice{
		{Title: "Planning <!channel>", Text: "<https://example.com|Ask & answer>"},
		{Title: strings.Repeat("&", 400)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := there.Taken()
	long := strings.Repeat("&amp;", 250) + "…"
	want := []slacktest.Message{{
		Text: "Planning &lt;!channel&gt;: &lt;https://example.com|Ask &amp; answer&gt;\n" + long,
		Blocks: []string{
			"*Planning &lt;!channel&gt;*\n&lt;https://example.com|Ask &amp; answer&gt;",
			"*" + long + "*",
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Slack got %+v\nwant      %+v", got, want)
	}
}

// TestSend_LeadsToThePage holds that a link is one only where there is a page.
func TestSend_LeadsToThePage(t *testing.T) {
	c, there, _ := connected(t)
	err := c.Send(t.Context(), []notice.Notice{{Title: "A task waits", Path: "/board"}, {Title: "The network is back"}}, func(n notice.Notice) string {
		if n.Path == "" {
			return ""
		}
		return "http://192.168.1.20:8080" + n.Path + "?task=1&ws=2"
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []slacktest.Message{{
		Text:   "A task waits\nThe network is back",
		Blocks: []string{"*A task waits*\n<http://192.168.1.20:8080/board?task=1&amp;ws=2|Open>", "*The network is back*"},
	}}
	if got := there.Taken(); !reflect.DeepEqual(got, want) {
		t.Errorf("Slack got %+v, want %+v", got, want)
	}
}

func TestSend_WhatSlackRefuses(t *testing.T) {
	one := []notice.Notice{{Title: "A task waits"}}
	for _, how := range []slacktest.Refusal{slacktest.Removed, slacktest.Archived, slacktest.Prohibited} {
		c, there, keep := connected(t)
		there.Refuse(how)
		if err := c.Send(t.Context(), one, nil); !errors.Is(err, slack.ErrEnded) || !strings.Contains(err.Error(), how.Word) {
			t.Errorf("%s: %v, want ErrEnded with the word", how.Word, err)
		}
		wantStatus(t, c, slack.Status{Connected: true, Ended: true})
		wantStatus(t, slack.NewConnection([]string{there.URL}, keep), slack.Status{Connected: true, Ended: true})
		if err := c.Send(t.Context(), one, nil); !errors.Is(err, notice.ErrNowhere) {
			t.Errorf("%s, again: %v, want ErrNowhere", how.Word, err)
		}
		// Another address, or the same one after somebody has allowed it, begins anew.
		there.Refuse(slacktest.Refusal{})
		if _, err := c.Connect(t.Context(), there.Address); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, c, slack.Status{Connected: true})
	}

	c, there, _ := connected(t)
	there.Refuse(slacktest.TooMany)
	if later, ok := errors.AsType[notice.Later](c.Send(t.Context(), one, nil)); !ok || later.After != 30*time.Second {
		t.Errorf("too many: %v %v, want to be asked again after 30 seconds", ok, later)
	}
	there.Refuse(slacktest.Refusal{Status: slacktest.TooMany.Status})
	if later, ok := errors.AsType[notice.Later](c.Send(t.Context(), one, nil)); !ok || later.After != time.Minute {
		t.Errorf("too many, without a time: %v %v, want a minute", ok, later)
	}
	there.Refuse(slacktest.Invalid)
	if err := c.Send(t.Context(), one, nil); !errors.Is(err, notice.ErrRefused) {
		t.Errorf("a message in a wrong form: %v, want ErrRefused", err)
	}
	there.Refuse(slacktest.Unavailable)
	if err := c.Send(t.Context(), one, nil); err == nil || errors.Is(err, notice.ErrRefused) || errors.Is(err, slack.ErrEnded) {
		t.Errorf("unavailable: %v, want an error that can pass", err)
	}
	wantStatus(t, c, slack.Status{Connected: true})
}

// TestTheAddressIsInNoError holds that a log never has it.
func TestTheAddressIsInNoError(t *testing.T) {
	const secret = "/services/T0/B0/secret"
	c := slack.NewConnection([]string{"http://127.0.0.1:1"}, &kept{value: `{"address":"http://127.0.0.1:1` + secret + `"}`})
	err := c.Send(t.Context(), []notice.Notice{{Title: "A task waits"}}, nil)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("no answer: %v, want an error without the address", err)
	}
	c = slack.NewConnection(slack.Services, &kept{value: secret})
	if _, err := c.Status(); !errors.Is(err, slack.ErrNotRead) || strings.Contains(err.Error(), "secret") {
		t.Errorf("a broken file: %v, want ErrNotRead without what is in it", err)
	}
}

func TestAConnectionThatCannotBeKept(t *testing.T) {
	broken := errors.New("the keyring is locked")
	c := slack.NewConnection(nil, &kept{unread: broken})
	if _, err := c.Status(); !errors.Is(err, slack.ErrNotRead) || !errors.Is(err, broken) {
		t.Errorf("status: %v, want ErrNotRead", err)
	}
	if err := c.Send(t.Context(), nil, nil); !errors.Is(err, slack.ErrNotRead) {
		t.Errorf("send: %v, want ErrNotRead", err)
	}

	c, there, keep := connected(t)
	keep.broken = broken
	if _, err := c.Connect(t.Context(), there.Address); !errors.Is(err, slack.ErrNotKept) {
		t.Errorf("connect: %v, want ErrNotKept", err)
	}
	if err := c.Disconnect(); !errors.Is(err, broken) {
		t.Errorf("disconnect: %v, want the reason", err)
	}
	wantStatus(t, c, slack.Status{Connected: true})
	// What has ended has ended, also when that cannot be kept.
	there.Refuse(slacktest.Removed)
	if err := c.Send(t.Context(), []notice.Notice{{Title: "A task waits"}}, nil); !errors.Is(err, slack.ErrEnded) {
		t.Errorf("send: %v, want ErrEnded", err)
	}
	wantStatus(t, c, slack.Status{Connected: true, Ended: true})
}
