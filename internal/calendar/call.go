// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"net/url"
	"regexp"
	"strings"
)

// callServices are the services for calls: the host, with everything below it, and
// how the path of a call begins there. The other pages of a service, such as those
// with its settings, are no calls.
var callServices = []struct {
	host string
	path *regexp.Regexp
}{
	{"meet.google.com", anyRoom},
	{"zoom.us", regexp.MustCompile(`^/(j|w|s|my|wc)/`)},
	{"zoomgov.com", regexp.MustCompile(`^/(j|w|s|my|wc)/`)},
	{"teams.microsoft.com", regexp.MustCompile(`^/(l/meetup-join|meet)/`)},
	{"teams.live.com", regexp.MustCompile(`^/meet/`)},
	{"webex.com", regexp.MustCompile(`^/(meet|join|wbxmjs)/|/j\.php$`)},
	{"whereby.com", anyRoom},
	{"8x8.vc", anyRoom},
	{"facetime.apple.com", regexp.MustCompile(`^/join`)},
	{"gotomeeting.com", regexp.MustCompile(`^/join/`)},
	{"app.slack.com", regexp.MustCompile(`^/huddle/`)},
	{"v.ringcentral.com", regexp.MustCompile(`^/join/`)},
}

var anyRoom = regexp.MustCompile(`^/[^/]`)

// ownServer finds the servers that organizations run themselves, most with Jitsi.
var ownServer = regexp.MustCompile(`^(meet|jitsi)\.[^.]+\.`)

var webAddress = regexp.MustCompile(`https://[^\s<>"'\\]+`)

// FindCall returns the first address in the texts at which one joins a call, or "".
// Most events have it only in their place or somewhere in their text. It knows the
// services by their hosts, since strangers write these texts, and a person presses a
// button that says "Join".
func FindCall(texts ...string) string {
	for _, text := range texts {
		for _, found := range webAddress.FindAllString(text, -1) {
			u, err := url.Parse(strings.TrimRight(found, ".,;:!?)]}*"))
			if err != nil {
				continue
			}
			if u = behind(u); isCall(u) {
				return u.String()
			}
		}
	}
	return ""
}

func isCall(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, s := range callServices {
		if within(host, s.host) {
			return s.path.MatchString(u.Path)
		}
	}
	return ownServer.MatchString(host) && anyRoom.MatchString(u.Path)
}

func within(host, domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }

// behind returns the address to which a link of Google or Outlook leads that has
// theirs before it.
func behind(u *url.URL) *url.URL {
	host, inner := strings.ToLower(u.Hostname()), ""
	switch {
	case host == "www.google.com" && u.Path == "/url":
		inner = u.Query().Get("q")
	case within(host, "safelinks.protection.outlook.com"):
		inner = u.Query().Get("url")
	}
	if inner == "" {
		return u
	}
	to, err := url.Parse(inner)
	if err != nil {
		return u
	}
	return to
}
