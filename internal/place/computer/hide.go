// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"bytes"
	"cmp"
	"io"
	"slices"
	"strings"
)

// hidden is what stands in an output in place of a secret.
const hidden = "•••"

// shortestSecret is how long a value has to be to be hidden, in bytes. A shorter one, such as
// "true" or a port, would be found everywhere and hide nothing that is worth it.
const shortestSecret = 6

// inNames are the parts of the name of a variable that say that its value is a secret.
var inNames = []string{"KEY", "TOKEN", "SECRET", "PASSWORD"}

// secretsOf returns the values that no output may have: all that given has, and those of the
// variables of env whose names say it.
func secretsOf(env []string, given map[string]string) []string {
	var secrets []string
	for _, variable := range env {
		name, value, _ := strings.Cut(variable, "=")
		if slices.ContainsFunc(inNames, func(part string) bool { return strings.Contains(strings.ToUpper(name), part) }) {
			secrets = append(secrets, value)
		}
	}
	for _, value := range given {
		secrets = append(secrets, value)
	}
	return slices.DeleteFunc(secrets, func(value string) bool { return len(value) < shortestSecret })
}

// hider writes to another writer what it gets, without secrets. It finds a secret also when
// that comes in parts, and keeps back what may be the beginning of one until close. It finds
// exact copies only: one that a command has put into another form goes through.
type hider struct {
	to      io.Writer
	secrets [][]byte // the longest first, because one can begin with another
	begins  [256]bool
	held    []byte
}

func newHider(to io.Writer, secrets []string) *hider {
	h := &hider{to: to}
	for _, secret := range secrets {
		h.secrets = append(h.secrets, []byte(secret))
		h.begins[secret[0]] = true
	}
	slices.SortFunc(h.secrets, func(a, b []byte) int { return cmp.Compare(len(b), len(a)) })
	return h
}

func (h *hider) Write(p []byte) (int, error) {
	h.held = append(h.held, p...)
	return len(p), h.pass(false)
}

// close writes what is kept back.
func (h *hider) close() error { return h.pass(true) }

func (h *hider) pass(all bool) error {
	var out []byte
	at := 0
	for at < len(h.held) {
		rest := h.held[at:]
		length, open := h.secretAt(rest)
		if open && !all {
			break
		}
		if length > 0 {
			out = append(out, hidden...)
			at += length
			continue
		}
		out = append(out, rest[0])
		at++
	}
	h.held = append(h.held[:0], h.held[at:]...)
	if len(out) == 0 {
		return nil
	}
	_, err := h.to.Write(out)
	return err
}

// secretAt returns how long the secret is with which text begins, or 0, and whether more of the
// text has to be known for that.
func (h *hider) secretAt(text []byte) (length int, open bool) {
	if !h.begins[text[0]] {
		return 0, false
	}
	for _, secret := range h.secrets {
		if bytes.HasPrefix(text, secret) {
			return len(secret), open
		}
		open = open || bytes.HasPrefix(secret, text)
	}
	return 0, open
}
