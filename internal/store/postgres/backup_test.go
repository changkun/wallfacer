// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package postgres

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"

	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// A database of a test, with a connection to look at it.
type database struct {
	*testing.T
	url  string
	conn *pgx.Conn
}

func newDatabase(t *testing.T) *database {
	t.Helper()
	d := &database{T: t, url: postgrestest.URL(t)}
	d.conn = d.connect()
	return d
}

func (d *database) connect() *pgx.Conn {
	d.Helper()
	conn, err := pgx.Connect(d.Context(), d.url)
	if err != nil {
		d.Fatal(err)
	}
	d.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func (d *database) run(sql string) {
	d.Helper()
	if _, err := d.conn.Exec(d.Context(), sql); err != nil {
		d.Fatalf("%s: %v", sql, err)
	}
}

func (d *database) list(sql string, args ...any) []string {
	d.Helper()
	rows, err := d.conn.Query(d.Context(), sql, args...)
	if err != nil {
		d.Fatal(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		d.Fatalf("%s: %v", sql, err)
	}
	return list
}

func (d *database) tables() []string {
	d.Helper()
	return d.list("SELECT tablename::text FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'schema_migrations' ORDER BY 1")
}

// update brings the tables to a version, as the server of that time did.
func (d *database) update(version uint) {
	d.Helper()
	files, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		d.Fatal(err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", files, pgxScheme(d.url))
	if err != nil {
		d.Fatal(err)
	}
	if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		d.Fatal(err)
	}
	if err := errors.Join(m.Close()); err != nil {
		d.Fatal(err)
	}
}

// rows of each table, with what a format of text can get wrong.
var rows = map[string]string{
	"spec_comment_threads":  `(id, org_id, workspace_id, spec_path, anchor, author_sub, created_at, resolved_at, status) VALUES ('t1', 'o1', 'w', 'a.md', '{"a": "\\ \" \t ü"}', 'ada', '2026-12-27 10:00:00.123456+05:30', NULL, 'open'), ('t2', '', '', '', '[]', '', 'infinity', '1900-01-01', '')`,
	"spec_comments":         `(id, thread_id, author_sub, body, created_at) VALUES ('c1', 't1', 'ada', E'\\.\n\\N\t\\\r\n"ä", 🙂 \x01', now()), ('c2', 't1', 'ada', '', now()), ('c3', 't2', 'bob', '\N', now())`,
	"people":                `VALUES ('ada', 'Ada', 'ada@example.com', '', 'o1', now()), ('bob', 'Bob', '', '', '', now())`,
	"identities":            `VALUES ('i1', 'ada', 'company', 'https://login.example.com', '1', 'Ada', '', now())`,
	"sessions":              `VALUES ('hash', 'ada', now())`,
	"organizations":         `VALUES ('o1', 'team', 'The Team', now())`,
	"memberships":           `VALUES ('m1', 'o1', 'ada', 'owner', now()), ('m2', 'o1', 'bob', 'member', now())`,
	"invitations":           `VALUES ('v1', 'hash', 'o1', 'ada', now(), now())`,
	"edges":                 `(id, secret, person, org, name, created, seen) VALUES ('e1', 'hash', 'ada', 'o1', 'laptop', now(), now())`,
	"edge_joins":            `VALUES ('j1', 'ABCD-EFGH', 'laptop', '', '', now())`,
	"organization_shipping": `VALUES ('o1', 'merge', 'make', '', '')`,
	"boards":                `VALUES ('b1', 'o1', 'Board', 'ada', 9223372036854775807, now(), now())`,
	"board_repositories":    `VALUES ('r1', 'b1', 'example.com/a', 'hash')`,
	"board_readers":         `VALUES ('d1', 'b1', 'e1', 'ada', now())`,
	"board_tasks": `VALUES ('k1', 'b1', 'Title', E'a\nb', '', '{}', '{"a,b", "c\"d", "NULL", "", "{}"}', 'ada', '', '', '', '', 'backlog', now(), true, ARRAY[NULL, 'x'],
		'', -1, 0, '', 0, '', now(), false, 'infinity', 1, now())`,
	"board_entries":      `VALUES ('n1', 'b1', 'k1', 'ada', 'says', '', 'text', now())`,
	"board_projects":     `VALUES ('b1/p1', 'b1', 'p1', 'Search', E'a\nb', '[]', now(), '0001-01-01', 2), ('b1/', 'b1', '', 'General', '', '[]', '0001-01-01', now(), 1)`,
	"board_files":        `VALUES ('b1/f1', 'b1', 'f1', 'a.png', 5, 'image/png', now(), '\x00ff0a5c09'), ('b1/f2', 'b1', 'f2', 'empty', 0, 'text/plain', now(), '')`,
	"board_notes":        `VALUES ('b1/n1', 'b1', 'n1', 'Said', E'a\nb', now(), '{"Ada, of the \"team\""}', 'p1', 'ada', 'bob', 2)`,
	"organization_rules": `VALUES ('o1', 3, '{}')`,
	"member_spending":    `VALUES ('s1', 'o1', 'ada', 'l', '2026-12', 0.1::float8 + 0.2::float8, 5, 1), ('s2', 'o1', 'bob', 'l', '2026-12', 'NaN', 5, 1)`,
}

// fill writes rows into each table that is there.
func (d *database) fill() {
	d.Helper()
	there := d.tables()
	for _, name := range slices.Concat(savedTables, unsavedTables) {
		if slices.Contains(there, name) {
			d.run("INSERT INTO " + name + " " + rows[name])
		}
	}
}

// content returns the rows of each table.
func (d *database) content() map[string][]string {
	d.Helper()
	d.run("SET extra_float_digits = 3")
	all := map[string][]string{}
	for _, name := range d.tables() {
		all[name] = d.list("SELECT t::text FROM " + name + " t ORDER BY 1")
	}
	return all
}

// shape returns the columns, rules and indexes of the tables, and their version.
func (d *database) shape() []string {
	d.Helper()
	return d.list(`
		SELECT format('%s.%s %s %s %s', table_name, column_name, data_type, is_nullable, column_default) FROM information_schema.columns WHERE table_schema = current_schema()
		UNION ALL SELECT conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace = current_schema()::regnamespace
		UNION ALL SELECT indexdef FROM pg_indexes WHERE schemaname = current_schema()
		UNION ALL SELECT format('version %s %s', version, dirty) FROM schema_migrations
		ORDER BY 1`)
}

func (d *database) save() []byte {
	d.Helper()
	var file bytes.Buffer
	if _, err := Save(d.Context(), d.url, "v1.2.3", &file); err != nil {
		d.Fatal(err)
	}
	return file.Bytes()
}

func (d *database) restore(file []byte) (Saved, error) {
	return Restore(d.Context(), d.url, bytes.NewReader(file), int64(len(file)))
}

// A new table is either in the list, after what it refers to, or left out on purpose.
func TestBackup_KnowsAllTables(t *testing.T) {
	d := newDatabase(t)
	d.update(latest)
	known := slices.Sorted(slices.Values(slices.Concat(savedTables, unsavedTables)))
	if there := d.tables(); !slices.Equal(there, known) {
		t.Errorf("the tables are %v, and a backup knows %v", there, known)
	}
	for _, pair := range d.list("SELECT conrelid::regclass || ' ' || confrelid::regclass FROM pg_constraint WHERE contype = 'f'") {
		from, to, _ := strings.Cut(pair, " ")
		if slices.Index(savedTables, from) < slices.Index(savedTables, to) {
			t.Errorf("%s refers to %s and is written before it", from, to)
		}
	}
	if sequences := d.list("SELECT relname::text FROM pg_class WHERE relkind = 'S'"); len(sequences) != 0 {
		t.Errorf("a backup does not keep where %v are", sequences)
	}
}

// A backup of any version becomes what an update makes of that database.
func TestBackup_OfEachVersion(t *testing.T) {
	for version := uint(1); version <= latest; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			t.Parallel()
			from, to := newDatabase(t), newDatabase(t)
			from.update(version)
			from.fill()
			file := from.save()
			saved, err := to.restore(file)
			if err != nil {
				t.Fatal(err)
			}

			from.update(latest)
			want := from.content()
			count := 0
			for name, lines := range want {
				if slices.Contains(unsavedTables, name) {
					want[name] = nil
					continue
				}
				count += len(lines)
				if version == latest && len(lines) == 0 {
					t.Errorf("the test has nothing in %s", name)
				}
			}
			if got := to.content(); !maps.EqualFunc(got, want, slices.Equal) {
				t.Errorf("restored\n%v, want\n%v", got, want)
			}
			if got, want := to.shape(), from.shape(); !slices.Equal(got, want) {
				t.Errorf("the tables are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if saved.Version != "v1.2.3" || int(saved.Rows) != count || time.Since(saved.Made) > time.Hour {
				t.Errorf("it says %+v, and there are %d rows", saved, count)
			}

			// It is the database of a server.
			st, err := New(t.Context(), to.url, to.url)
			if err != nil {
				t.Fatal(err)
			}
			st.Close()
		})
	}
}

// The codes with which computers join are in the database as they are.
func TestBackup_HasNoCodes(t *testing.T) {
	d := newDatabase(t)
	d.update(latest)
	d.fill()
	file := d.save()
	archive, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range archive.File {
		if text := unpack(t, f); strings.Contains(text, "ABCD-EFGH") {
			t.Errorf("%s has a code: %s", f.Name, text)
		}
	}
}

func unpack(t *testing.T, f *zip.File) string {
	t.Helper()
	in, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	text, err := io.ReadAll(in)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// meanwhile does something once, when the first part of a backup is written.
type meanwhile struct {
	bytes.Buffer
	do func()
}

func (m *meanwhile) Write(p []byte) (int, error) {
	if m.do != nil {
		m.do()
		m.do = nil
	}
	return m.Buffer.Write(p)
}

// What is written while a backup is made is not in it, also in tables that it has not come
// to. An update of the tables has to wait.
func TestBackup_IsOfOneMoment(t *testing.T) {
	from, to := newDatabase(t), newDatabase(t)
	from.update(latest)
	from.fill()
	// More than is held back before the first part goes out.
	from.run("INSERT INTO spec_comments SELECT gen_random_uuid(), 't1', '', '', gen_random_uuid()::text, now(), NULL FROM generate_series(1, 5000)")
	want := from.content()
	did := false
	file := &meanwhile{do: func() {
		did = true
		from.run("INSERT INTO people VALUES ('carol', 'Carol', '', '', '', now())")
		from.run("DELETE FROM board_entries")
		from.run("SET lock_timeout = '100ms'")
		if _, err := from.conn.Exec(t.Context(), "TRUNCATE schema_migrations"); err == nil || !strings.Contains(err.Error(), "lock timeout") {
			t.Errorf("an update of the tables goes on meanwhile: %v", err)
		}
	}}
	if _, err := Save(t.Context(), from.url, "", file); err != nil {
		t.Fatal(err)
	}
	if !did {
		t.Fatal("nothing was written before the end")
	}
	if _, err := to.restore(file.Bytes()); err != nil {
		t.Fatal(err)
	}
	want["edge_joins"] = nil
	if got := to.content(); !maps.EqualFunc(got, want, slices.Equal) {
		t.Error("the backup is not of the moment at which it began")
	}
}

// A backup that begins while the tables are updated waits, and then sees them as they are.
func TestBackup_WaitsForAnUpdate(t *testing.T) {
	d := newDatabase(t)
	d.update(latest)
	d.run("BEGIN")
	d.run("TRUNCATE schema_migrations")
	failed := make(chan error, 1)
	go func() {
		_, err := Save(t.Context(), d.url, "", io.Discard)
		failed <- err
	}()
	other := d.connect()
	testwait.For(t, func() bool {
		var waits bool
		err := other.QueryRow(t.Context(), "SELECT EXISTS (SELECT FROM pg_locks WHERE NOT granted AND relation = to_regclass('schema_migrations'))").Scan(&waits)
		return err == nil && waits
	})
	d.run(fmt.Sprintf("INSERT INTO schema_migrations VALUES (%d, true)", latest+1))
	d.run("COMMIT")
	if err := <-failed; !errors.Is(err, ErrChanging) {
		t.Errorf("the backup says %v", err)
	}
}

func TestSave_Refuses(t *testing.T) {
	for want, prepare := range map[error]func(*database){
		ErrNoTables: func(*database) {},
		ErrChanging: func(d *database) { d.update(latest); d.run("UPDATE schema_migrations SET dirty = true") },
		ErrNewerTables: func(d *database) {
			d.update(latest)
			d.run(fmt.Sprintf("UPDATE schema_migrations SET version = %d", latest+1))
		},
	} {
		d := newDatabase(t)
		prepare(d)
		if _, err := Save(t.Context(), d.url, "", io.Discard); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
	d := newDatabase(t)
	d.update(1)
	d.run("TRUNCATE schema_migrations")
	if _, err := Save(t.Context(), d.url, "", io.Discard); !errors.Is(err, ErrNoTables) {
		t.Errorf("without a version: %v", err)
	}
}

// repack returns a backup with another text in one of its files.
func repack(t *testing.T, file []byte, name string, change func(string) string) []byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range archive.File {
		text := unpack(t, f)
		if f.Name == name {
			text = change(text)
		}
		to, err := w.Create(f.Name)
		if err == nil {
			_, err = io.WriteString(to, text)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A restore that fails leaves an empty database, for another try.
func TestRestore_IsAllOrNothing(t *testing.T) {
	from, to := newDatabase(t), newDatabase(t)
	from.update(latest)
	from.fill()
	good := from.save()
	replace := func(old, with string) func(string) string {
		return func(text string) string {
			if !strings.Contains(text, old) {
				t.Fatalf("there is no %s in %s", old, text)
			}
			return strings.Replace(text, old, with, 1)
		}
	}
	flipped := bytes.Clone(good)
	flipped[bytes.Index(flipped, []byte("board_entries"))+len("board_entries")+30] ^= 0xff
	for name, tt := range map[string]struct {
		file []byte
		want error // nil for one that the database says
	}{
		"no file":       {nil, ErrNoBackup},
		"another file":  {[]byte("a letter"), ErrNoBackup},
		"cut off":       {good[:len(good)-100], ErrNoBackup},
		"changed":       {flipped, ErrNoBackup},
		"no manifest":   {repack(t, good, backupManifest, func(string) string { return "" }), ErrNoBackup},
		"a table less":  {repack(t, good, backupManifest, replace(`"table":"people"`, `"table":"persons"`)), ErrNoBackup},
		"a newer form":  {repack(t, good, backupManifest, replace(`"format":1`, `"format":2`)), ErrNewerBackup},
		"newer tables":  {repack(t, good, backupManifest, replace(fmt.Sprintf(`"tables":%d`, latest), fmt.Sprintf(`"tables":%d`, latest+1))), ErrNewerBackup},
		"nobody":        {repack(t, good, "people", func(string) string { return "" }), nil},
		"another shape": {repack(t, good, "board_entries", func(string) string { return "one\ttwo\n" }), nil},
	} {
		_, err := to.restore(tt.file)
		if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
		if left := to.list("SELECT relname::text FROM pg_class WHERE relnamespace = current_schema()::regnamespace"); len(left) != 0 {
			t.Fatalf("%s: %v are left", name, left)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Restore(ended, to.url, bytes.NewReader(good), int64(len(good))); !errors.Is(err, context.Canceled) {
		t.Errorf("interrupted: %v", err)
	}
	if _, err := to.restore(good); err != nil {
		t.Errorf("after all of them: %v", err)
	}
}

// Whatever a server has written stays, also when it is only its empty tables.
func TestRestore_NeedsAnEmptyDatabase(t *testing.T) {
	from := newDatabase(t)
	from.update(latest)
	from.fill()
	file, before := from.save(), from.content()
	if _, err := from.restore(file); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("over itself: %v", err)
	}
	if after := from.content(); !maps.EqualFunc(after, before, slices.Equal) {
		t.Error("the restore that was refused has changed something")
	}
	for name, sql := range map[string]string{
		"a version alone": "CREATE TABLE schema_migrations (version bigint)",
		"one table":       "CREATE TABLE edge_joins (id text)",
	} {
		d := newDatabase(t)
		d.run(sql)
		if _, err := d.restore(file); !errors.Is(err, ErrNotEmpty) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBackup_WithoutTheDatabase(t *testing.T) {
	const nowhere = "postgres://u:secret@127.0.0.1:1/wallfacer"
	if _, err := Save(t.Context(), nowhere, "", io.Discard); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a backup of nothing: %v", err)
	}
}
