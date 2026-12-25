// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package postgrestest gives each test a database of its own, so that tests of
// several packages can run at the same time.
package postgrestest

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Variable names the server that the databases are made on. Its user has to be
// allowed to create one.
const Variable = "WALLFACER_TEST_DATABASE_URL"

// Available reports whether there is a server to test with.
func Available() bool { return os.Getenv(Variable) != "" }

// URL returns the address of an empty database, which is gone after the test.
// The test is skipped without a server.
func URL(t testing.TB) string {
	t.Helper()
	if !Available() {
		t.Skip(Variable + " is not set")
	}
	server := os.Getenv(Variable)
	address, err := url.Parse(server)
	if err != nil {
		t.Fatalf("%s: %v", Variable, err)
	}
	name := "wallfacer_test_" + strings.ToLower(rand.Text())
	run(t, server, "CREATE DATABASE "+name)
	// FORCE ends the connections of a test that failed before it closed them.
	t.Cleanup(func() { run(t, server, "DROP DATABASE "+name+" WITH (FORCE)") })
	address.Path = "/" + name
	return address.String()
}

// Pooled returns the address of a database for connections that send each
// statement without asking the server to describe it, which is all that a pooler
// allows. A parameter that is bound with a wrong type fails there alone.
func Pooled(t testing.TB, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("default_query_exec_mode", "exec")
	u.RawQuery = q.Encode()
	return u.String()
}

func run(t testing.TB, server, statement string) {
	t.Helper()
	ctx := context.Background() // the one of the test is over when it cleans up
	conn, err := pgx.Connect(ctx, server)
	if err != nil {
		t.Fatalf("connect to %s: %v", Variable, err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}
