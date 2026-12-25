// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package signin

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// known are the services that need no address and no name from whoever sets the
// server up. Both ask for a secret.
var known = map[string]struct{ name, address string }{
	"google": {"Google", "https://accounts.google.com"},
	"github": {"GitHub", gitHubAddress},
}

// serviceID is a word that can stand in an address and in the name of a
// variable.
var serviceID = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

// Services returns the services that the settings turn on, in the order they
// are listed there:
//
//	WALLFACER_SIGNIN=google,github,company
//	WALLFACER_SIGNIN_GOOGLE_CLIENT_ID=…
//	WALLFACER_SIGNIN_GOOGLE_CLIENT_SECRET=…    for others where they gave one
//	WALLFACER_SIGNIN_COMPANY_ISSUER=https://login.example.com
//	WALLFACER_SIGNIN_COMPANY_NAME=Example      what the button says
//
// Google and GitHub have a name and an address already. An address given for
// GitHub is that of a GitHub Enterprise Server.
//
// base is the address of this server. A mistake in the settings is an error
// that names the variable, because a button that leads nowhere is found out by
// somebody who cannot mend it.
func Services(lookup func(string) string, base string) ([]Service, error) {
	var services []Service
	seen := map[string]bool{}
	for id := range strings.SplitSeq(lookup("WALLFACER_SIGNIN"), ",") {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" {
			continue
		}
		if !serviceID.MatchString(id) {
			return nil, fmt.Errorf("WALLFACER_SIGNIN: %q is no name for a service; use letters and digits", id)
		}
		if seen[id] {
			return nil, fmt.Errorf("WALLFACER_SIGNIN names %s twice", id)
		}
		seen[id] = true
		s, err := service(id, lookup, base)
		if err != nil {
			return nil, err
		}
		services = append(services, s)
	}
	return services, nil
}

func service(id string, lookup func(string) string, base string) (Service, error) {
	variable := func(name string) string { return "WALLFACER_SIGNIN_" + strings.ToUpper(id) + "_" + name }
	setting := func(name string) string { return strings.TrimSpace(lookup(variable(name))) }

	preset, isKnown := known[id]
	issuer := cmp.Or(setting("ISSUER"), preset.address)
	if err := checkIssuer(issuer); err != nil {
		return Service{}, fmt.Errorf("%s: %w", variable("ISSUER"), err)
	}
	client := Client{ID: setting("CLIENT_ID"), Secret: setting("CLIENT_SECRET"), Callback: CallbackAddress(base, id)}
	if client.ID == "" {
		return Service{}, fmt.Errorf("%s is not set, but WALLFACER_SIGNIN names %s", variable("CLIENT_ID"), id)
	}
	if isKnown && client.Secret == "" {
		return Service{}, fmt.Errorf("%s is not set, and %s asks for it", variable("CLIENT_SECRET"), preset.name)
	}
	s := Service{ID: id, Name: cmp.Or(setting("NAME"), preset.name, id), Provider: NewOpenID(issuer, client)}
	if id == "github" {
		s.Provider = NewGitHub(issuer, client)
	}
	return s, nil
}

// CallbackAddress is where a service sends the browser back to, and what has to
// be entered when this server is registered there. Each service has one of its
// own, so an answer of one cannot be passed off as that of another.
func CallbackAddress(base, id string) string {
	return strings.TrimSuffix(base, "/") + "/signin/" + id + "/callback"
}

// checkIssuer checks the address of a service. The keys that its signatures are
// checked with come from there, so it needs TLS, except on this machine.
func checkIssuer(address string) error {
	if address == "" {
		return errors.New("it is not set; it is the address of the service, such as https://login.example.com")
	}
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	if u.Host == "" || u.Scheme != "https" && (u.Scheme != "http" || !onThisMachine(u.Hostname())) {
		return fmt.Errorf("%q does not begin with https://", address)
	}
	return nil
}

func onThisMachine(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}
