// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/calendar"
)

func TestPlainText(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, want string }{
		"plain":                  {"  Agenda:\r\n1. a < b && c > d\r\n", "Agenda:\n1. a < b && c > d"},
		"address in brackets":    {"Join <https://zoom.us/j/1> or write <ana@example.com>", "Join <https://zoom.us/j/1> or write <ana@example.com>"},
		"brackets within HTML":   {"Join<br><https://zoom.us/j/1>", "Join\n<https://zoom.us/j/1>"},
		"lines of Google":        {"Hi all,\nplease read <b>this</b><br>Thanks &amp; bye", "Hi all,\nplease read this\nThanks & bye"},
		"entities alone":         {"Q&amp;A with&nbsp;Ana", "Q&A with Ana"},
		"paragraphs":             {"<p>One</p><p>Two</p><div>Three</div><div>Four</div>", "One\n\nTwo\n\nThree\nFour"},
		"list":                   {"Topics<ul><li>Budget</li><li>Hiring</li></ul>Bye", "Topics\n- Budget\n- Hiring\nBye"},
		"link with words":        {`<a href="https://example.com/doc">The document</a>`, "The document (https://example.com/doc)"},
		"link with itself":       {`<a href="https://example.com/doc">https://example.com/doc</a>`, "https://example.com/doc"},
		"link of another kind":   {`<a href="mailto:ana@example.com">Ana</a> <a href="javascript:alert(1)">x</a>`, "Ana x"},
		"what is not for people": {"<html><head><title>T</title><style>p{color:red}</style></head><body><p>Text</p><script>alert(1)</script></body></html>", "Text"},
		"many empty lines":       {"a\n\n\n\n \nb", "a\n\nb"},
		"cells":                  {"<table><tr><td>PIN</td><td>1234</td></tr><tr><td>Phone</td><td>0</td></tr></table>", "PIN 1234\nPhone 0"},
		"nothing":                {"<br><p> </p>", ""},
	} {
		if got := calendar.PlainText(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestPlainText_IsNoLongerThanWhatIsRead(t *testing.T) {
	t.Parallel()
	if got := utf8.RuneCountInString(calendar.PlainText(strings.Repeat("ä", 1<<20))); got > 10_010 {
		t.Errorf("%d characters are kept", got)
	}
}

func TestFindCall(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		texts []string
		want  string
	}{
		"Google Meet":          {[]string{"", "Join: https://meet.google.com/abc-defg-hij."}, "https://meet.google.com/abc-defg-hij"},
		"Zoom":                 {[]string{"https://us02web.zoom.us/j/123?pwd=x.1"}, "https://us02web.zoom.us/j/123?pwd=x.1"},
		"Teams":                {[]string{"Room 1", "<https://teams.microsoft.com/l/meetup-join/19%3ameeting_x%40thread.v2/0?context=%7b%7d>"}, "https://teams.microsoft.com/l/meetup-join/19%3ameeting_x%40thread.v2/0?context=%7b%7d"},
		"Teams, options first": {[]string{"https://teams.microsoft.com/meetingOptions/?x=1 https://teams.microsoft.com/meet/9?p=a"}, "https://teams.microsoft.com/meet/9?p=a"},
		"Webex":                {[]string{"https://acme.webex.com/acme/j.php?MTID=m1"}, "https://acme.webex.com/acme/j.php?MTID=m1"},
		"Jitsi":                {[]string{"(https://meet.jit.si/OurRoom)"}, "https://meet.jit.si/OurRoom"},
		"own server":           {[]string{"https://jitsi.example.org/standup"}, "https://jitsi.example.org/standup"},
		"Whereby":              {[]string{"https://whereby.com/ana"}, "https://whereby.com/ana"},
		"behind Outlook":       {[]string{"https://eur01.safelinks.protection.outlook.com/?url=https%3A%2F%2Fzoom.us%2Fj%2F7&data=05"}, "https://zoom.us/j/7"},
		"behind Google":        {[]string{"https://www.google.com/url?q=https://zoom.us/j/7&sa=D"}, "https://zoom.us/j/7"},
		"the place first":      {[]string{"https://zoom.us/j/1", "https://meet.google.com/abc-defg-hij"}, "https://zoom.us/j/1"},
		"another page":         {[]string{"https://zoom.us/download https://meet.google.com/ https://example.com/j/1"}, ""},
		"a host that looks so": {[]string{"https://evil-zoom.us/j/1 https://zoom.us.example.com/j/1 https://zoom.us@example.com/j/1"}, ""},
		"without encryption":   {[]string{"http://zoom.us/j/1"}, ""},
		"http behind Google":   {[]string{"https://www.google.com/url?q=http://zoom.us/j/7"}, ""},
		"with a name in it":    {[]string{"https://example.com%2f@zoom.us/j/1"}, ""},
		"no address":           {[]string{"https://", "https://%zz", ""}, ""},
	} {
		if got := calendar.FindCall(c.texts...); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
