// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package joining is what a computer and a server say to each other when the
// computer joins the server.
//
// The computer sends a [Request] and shows the code of the [Offer] that comes
// back. A person who is signed in at the server compares it in a browser and
// confirms. The computer then trades its [Claim] for a [Grant], whose token is
// its own: it acts there for that person, in the organization that they chose.
package joining

// A Request is a computer that asks to join.
type Request struct {
	Name string `json:"name"` // what the computer calls itself
}

// An Offer is what a computer shows and does until somebody confirms it.
type Offer struct {
	Code    string `json:"code"`    // for the person to compare
	Address string `json:"address"` // of the page where they confirm it
	Secret  string `json:"secret"`  // to fetch the token with
	Seconds int    `json:"seconds"` // how long the code works
}

// A Claim is what a computer fetches its token with.
type Claim struct {
	Secret string `json:"secret"`
}

// A Grant is what a computer goes by once it has joined. It is empty while nobody
// has confirmed the code.
type Grant struct {
	Token string `json:"token"`
	Account
}

// An Account is a computer that has joined and whom it acts for.
type Account struct {
	ID           string `json:"id"`       // of the computer, a new one each time it joins
	Computer     string `json:"computer"` // its name
	PersonID     string `json:"person_id"`
	Person       string `json:"person"`
	Organization string `json:"organization"`
	// OrganizationID stays when an owner gives the organization another name.
	OrganizationID string `json:"organization_id"`
}
