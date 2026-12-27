// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"cmp"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakePostgres speaks the PostgreSQL wire protocol on a local listener and
// keeps its tables in memory. The tables, with their column types, NOT NULL
// constraints, defaults and foreign keys, are read from the migration files,
// and each statement is carried out from its own text: the columns it names,
// its conditions, its order and its conflict clause. A store that selects a
// column under another field, drops a condition or binds a value the column
// refuses therefore gets a wrong or failed answer here, as it would from a
// real server. A statement outside the subset below is a syntax error.
type fakePostgres struct {
	t     *testing.T
	ln    net.Listener
	types *pgtype.Map

	mu     sync.Mutex
	tables map[string]*fakeTable
	faults []fakeFault
}

type fakeTable struct {
	columns []fakeColumn
	rows    map[string]fakeRow // by the id column
}

type fakeColumn struct {
	name       string
	oid        uint32
	notNull    bool
	hasDefault bool
	deflt      any
	references string
}

// fakeRow maps a column to its value: string, bool, time.Time, or nil for NULL.
type fakeRow map[string]any

// fakeFault makes a statement that contains match fail, either when it is
// prepared or when it runs. A failing run sends its rows before the error.
type fakeFault struct {
	stage string // "prepare" or "run"
	match string
}

type fakeError struct{ code, message string }

func (e *fakeError) Error() string { return e.message + " (" + e.code + ")" }

func sqlErrorf(code, format string, args ...any) error {
	return &fakeError{code, fmt.Sprintf(format, args...)}
}

var columnTypes = map[string]uint32{
	"text": pgtype.TextOID, "jsonb": pgtype.JSONBOID,
	"boolean": pgtype.BoolOID, "timestamptz": pgtype.TimestamptzOID,
}

var (
	createTable = regexp.MustCompile(`(?s)CREATE TABLE IF NOT EXISTS (\w+) \((.*?)\n\);`)
	addColumn   = regexp.MustCompile(`(?m)^ALTER TABLE (\w+) ADD COLUMN(.*);$`)
	columnLine  = regexp.MustCompile(`(?m)^\s+(\w+)\s+(text|jsonb|boolean|timestamptz)\b(.*?),?$`)
	defaultTerm = regexp.MustCompile(`DEFAULT (false|'')`)
	foreignKey  = regexp.MustCompile(`REFERENCES (\w+)\(id\)`)

	selectSQL = regexp.MustCompile(`^SELECT (.+) FROM (\w+) WHERE (.+?)(?: ORDER BY (\w+))?$`)
	insertSQL = regexp.MustCompile(`^INSERT INTO (\w+) \((.+?)\) VALUES \((.+?)\) ON CONFLICT \(id\) DO UPDATE SET (.+)$`)
	updateSQL = regexp.MustCompile(`^UPDATE (\w+) SET (\w+) = \$(\d+) WHERE (.+)$`)
	condition = regexp.MustCompile(`^(\w+) = (?:\$(\d+)|ANY\(\$(\d+)\)|(''))$`)
	excluded  = regexp.MustCompile(`^(\w+) = EXCLUDED\.(\w+)$`)
)

// newFakePostgres starts the server with the migrated, empty tables.
func newFakePostgres(t *testing.T) *fakePostgres {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "store", "postgres", "migrations", "*.up.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("migration files = %v, %v", files, err)
	}
	db := &fakePostgres{t: t, types: pgtype.NewMap(), tables: map[string]*fakeTable{}}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// A checkout on Windows may carry CRLF line ends.
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		for _, m := range createTable.FindAllStringSubmatch(text, -1) {
			db.tables[m[1]] = &fakeTable{rows: map[string]fakeRow{}, columns: columnsIn(m[2])}
		}
		for _, m := range addColumn.FindAllStringSubmatch(text, -1) {
			if tab := db.tables[m[1]]; tab != nil {
				tab.columns = append(tab.columns, columnsIn(m[2])...)
			}
		}
	}
	db.ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := db.ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { db.serve(conn) })
		}
	})
	t.Cleanup(func() {
		_ = db.ln.Close()
		wg.Wait()
	})
	return db
}

// columnsIn reads the lines of a migration that describe columns.
func columnsIn(lines string) (columns []fakeColumn) {
	for _, c := range columnLine.FindAllStringSubmatch(lines, -1) {
		col := fakeColumn{name: c[1], oid: columnTypes[c[2]], notNull: strings.Contains(c[3], "NOT NULL") || strings.Contains(c[3], "PRIMARY KEY")}
		if d := defaultTerm.FindStringSubmatch(c[3]); d != nil {
			col.hasDefault, col.deflt = true, any("")
			if d[1] == "false" {
				col.deflt = false
			}
		}
		if r := foreignKey.FindStringSubmatch(c[3]); r != nil {
			col.references = r[1]
		}
		columns = append(columns, col)
	}
	return columns
}

// store opens the comment store on a pool in the given query exec mode.
func (db *fakePostgres) store(mode string) CommentStore {
	db.t.Helper()
	pool, err := pgxpool.New(db.t.Context(), fmt.Sprintf(
		"postgres://u@%s/wallfacer?sslmode=disable&default_query_exec_mode=%s", db.ln.Addr(), mode))
	if err != nil {
		db.t.Fatalf("open pool: %v", err)
	}
	db.t.Cleanup(pool.Close) // runs before the server's own cleanup waits
	return NewPostgresCommentStore(pool)
}

// failWhen installs the one fault in effect; an empty stage removes it.
func (db *fakePostgres) failWhen(stage, match string) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.faults = nil
	if stage != "" {
		db.faults = []fakeFault{{stage, match}}
	}
}

func (db *fakePostgres) fault(stage, sql string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, f := range db.faults {
		if f.stage == stage && strings.Contains(sql, f.match) {
			return sqlErrorf("57014", "injected %s failure", stage)
		}
	}
	return nil
}

// row returns a copy of a stored row, or nil.
func (db *fakePostgres) row(table, id string) fakeRow {
	db.mu.Lock()
	defer db.mu.Unlock()
	return maps.Clone(db.tables[table].rows[id])
}

// put stores a value directly, past the constraints.
func (db *fakePostgres) put(table, id, column string, v any) {
	db.mu.Lock()
	defer db.mu.Unlock()
	row := maps.Clone(db.tables[table].rows[id])
	row[column] = v
	db.tables[table].rows[id] = row
}

func (db *fakePostgres) column(table, name string) (fakeColumn, error) {
	tab := db.tables[table]
	if tab == nil {
		return fakeColumn{}, sqlErrorf("42P01", "relation %q does not exist", table)
	}
	i := slices.IndexFunc(tab.columns, func(c fakeColumn) bool { return c.name == name })
	if i < 0 {
		return fakeColumn{}, sqlErrorf("42703", "column %q of %q does not exist", name, table)
	}
	return tab.columns[i], nil
}

// fakeStatement is one parsed SELECT, INSERT or UPDATE.
type fakeStatement struct {
	table   string
	params  map[int]uint32 // parameter number to its type
	outputs []fakeColumn   // SELECT
	where   []fakeCondition
	orderBy string
	inserts []fakeColumn // INSERT; inserts[i] takes parameter values[i]
	values  []int
	updates [][2]string // column, EXCLUDED column
	set     string      // UPDATE; the column that takes the parameter to
	to      int
}

type fakeCondition struct {
	column string
	param  int // or 0 for the empty text
	any    bool
}

func (c fakeCondition) holds(row fakeRow, args map[int]any) bool {
	switch {
	case c.any:
		return slices.Contains(args[c.param].([]string), row[c.column].(string))
	case c.param == 0:
		return row[c.column] == ""
	default:
		return row[c.column] == args[c.param]
	}
}

// parseWhere reads the conditions of a statement into it.
func (db *fakePostgres) parseWhere(st *fakeStatement, text string) error {
	for term := range strings.SplitSeq(text, " AND ") {
		c := condition.FindStringSubmatch(term)
		if c == nil {
			return sqlErrorf("42601", "cannot read condition %q", term)
		}
		col, err := db.column(st.table, c[1])
		if err != nil {
			return err
		}
		n := 0
		if c[4] == "" {
			n, _ = strconv.Atoi(c[2] + c[3])
			st.params[n] = col.oid
		}
		if c[3] != "" {
			st.params[n] = pgtype.TextArrayOID
		}
		st.where = append(st.where, fakeCondition{col.name, n, c[3] != ""})
	}
	return nil
}

func (db *fakePostgres) parse(sql string) (*fakeStatement, error) {
	if m := selectSQL.FindStringSubmatch(sql); m != nil {
		st := &fakeStatement{table: m[2], params: map[int]uint32{}, orderBy: m[4]}
		for name := range strings.SplitSeq(m[1], ", ") {
			col, err := db.column(st.table, name)
			if err != nil {
				return nil, err
			}
			st.outputs = append(st.outputs, col)
		}
		return st, db.parseWhere(st, m[3])
	}
	if m := updateSQL.FindStringSubmatch(sql); m != nil {
		col, err := db.column(m[1], m[2])
		if err != nil {
			return nil, err
		}
		n, _ := strconv.Atoi(m[3])
		st := &fakeStatement{table: m[1], params: map[int]uint32{n: col.oid}, set: col.name, to: n}
		return st, db.parseWhere(st, m[4])
	}
	if m := insertSQL.FindStringSubmatch(sql); m != nil {
		st := &fakeStatement{table: m[1], params: map[int]uint32{}}
		names, values := strings.Split(m[2], ", "), strings.Split(m[3], ",")
		if len(names) != len(values) {
			return nil, sqlErrorf("42601", "INSERT names %d columns and gives %d values", len(names), len(values))
		}
		for i, name := range names {
			col, err := db.column(st.table, name)
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(strings.TrimPrefix(values[i], "$"))
			if err != nil {
				return nil, sqlErrorf("42601", "cannot read value %q", values[i])
			}
			st.params[n] = col.oid
			st.inserts, st.values = append(st.inserts, col), append(st.values, n)
		}
		for term := range strings.SplitSeq(m[4], ", ") {
			c := excluded.FindStringSubmatch(term)
			if c == nil {
				return nil, sqlErrorf("42601", "cannot read assignment %q", term)
			}
			for _, name := range c[1:] {
				if _, err := db.column(st.table, name); err != nil {
					return nil, err
				}
			}
			st.updates = append(st.updates, [2]string{c[1], c[2]})
		}
		return st, nil
	}
	return nil, sqlErrorf("42601", "statement outside the fake's subset: %s", sql)
}

// decode reads one bound parameter as the type its place in the statement has.
func (db *fakePostgres) decode(oid uint32, format int16, src []byte) (any, error) {
	if src == nil {
		return nil, nil
	}
	var err error
	switch oid {
	case pgtype.BoolOID:
		var v bool
		err = db.types.Scan(oid, format, src, &v)
		return v, err
	case pgtype.TimestamptzOID:
		var v time.Time
		err = db.types.Scan(oid, format, src, &v)
		return v, err
	case pgtype.TextArrayOID:
		var v []string
		err = db.types.Scan(oid, format, src, &v)
		return v, err
	case pgtype.JSONBOID:
		if format == pgtype.BinaryFormatCode {
			src = src[1:] // the version byte
		}
		if !jsontext.Value(src).IsValid() {
			return nil, sqlErrorf("22P02", "invalid input syntax for type json: %.20q", src)
		}
	}
	return string(src), nil
}

// run carries out st and returns the rows a SELECT yields.
func (db *fakePostgres) run(st *fakeStatement, args map[int]any) ([]fakeRow, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	tab := db.tables[st.table]
	matches := func(row fakeRow) bool {
		return !slices.ContainsFunc(st.where, func(c fakeCondition) bool { return !c.holds(row, args) })
	}
	if st.set != "" {
		for id, row := range tab.rows {
			if matches(row) {
				row = maps.Clone(row)
				row[st.set] = args[st.to]
				tab.rows[id] = row
			}
		}
		return nil, nil
	}
	if st.outputs != nil {
		var out []fakeRow
		for _, row := range tab.rows {
			if matches(row) {
				out = append(out, row)
			}
		}
		// Without ORDER BY the rows come in reverse, an order no caller expects.
		slices.SortFunc(out, func(a, b fakeRow) int {
			if st.orderBy == "" {
				return cmp.Compare(b["id"].(string), a["id"].(string))
			}
			return cmp.Compare(a[st.orderBy].(string), b[st.orderBy].(string))
		})
		return out, nil
	}

	row := fakeRow{}
	for _, col := range tab.columns {
		if i := slices.IndexFunc(st.inserts, func(c fakeColumn) bool { return c.name == col.name }); i >= 0 {
			row[col.name] = args[st.values[i]]
		} else if col.hasDefault {
			row[col.name] = col.deflt
		}
		if col.notNull && row[col.name] == nil {
			return nil, sqlErrorf("23502", "null value in column %q", col.name)
		}
		if col.references != "" && db.tables[col.references].rows[row[col.name].(string)] == nil {
			return nil, sqlErrorf("23503", "%s has no row %v", col.references, row[col.name])
		}
	}
	id := row["id"].(string)
	if old := tab.rows[id]; old != nil {
		updated := maps.Clone(old)
		for _, u := range st.updates {
			updated[u[0]] = row[u[1]]
		}
		row = updated
	}
	tab.rows[id] = row
	return nil, nil
}

// snapshot copies the rows of every table; the rows themselves are replaced
// and never changed in place.
func (db *fakePostgres) snapshot() map[string]map[string]fakeRow {
	db.mu.Lock()
	defer db.mu.Unlock()
	out := map[string]map[string]fakeRow{}
	for name, tab := range db.tables {
		out[name] = maps.Clone(tab.rows)
	}
	return out
}

func (db *fakePostgres) restore(rows map[string]map[string]fakeRow) {
	db.mu.Lock()
	defer db.mu.Unlock()
	for name, r := range rows {
		db.tables[name].rows = r
	}
}

// formatCode is the format of value i given a list of codes, by the protocol's
// rule: no code means text, one code applies to all.
func formatCode(codes []int16, i int) int16 {
	switch len(codes) {
	case 0:
		return pgtype.TextFormatCode
	case 1:
		return codes[0]
	default:
		return codes[i]
	}
}

// serve answers one connection until the client leaves. It handles one
// connection's transaction at a time and does not isolate connections from
// each other.
func (db *fakePostgres) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	be := pgproto3.NewBackend(conn, conn)
	if _, err := be.ReceiveStartupMessage(); err != nil {
		db.t.Errorf("fake postgres: startup: %v", err)
		return
	}
	be.Send(&pgproto3.AuthenticationOk{})
	be.Send(&pgproto3.BackendKeyData{ProcessID: 1, SecretKey: []byte{0, 0, 0, 1}})
	be.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})

	type prepared struct {
		sql  string
		st   *fakeStatement
		oids []uint32
	}
	statements := map[string]prepared{}
	var (
		bound   prepared
		args    map[int]any
		formats []int16
		failed  bool // skip messages until the next Sync
		tx      byte = 'I'
		before  map[string]map[string]fakeRow
	)
	fail := func(err error) {
		var fe *fakeError
		if !errors.As(err, &fe) {
			fe = &fakeError{"XX000", err.Error()}
		}
		be.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: fe.code, Message: fe.message})
		failed = true
		if tx == 'T' {
			tx = 'E'
		}
	}
	describeRows := func(st *fakeStatement, formats []int16) {
		if st.outputs == nil {
			be.Send(&pgproto3.NoData{})
			return
		}
		desc := &pgproto3.RowDescription{}
		for i, c := range st.outputs {
			desc.Fields = append(desc.Fields, pgproto3.FieldDescription{
				Name: []byte(c.name), DataTypeOID: c.oid, DataTypeSize: -1, TypeModifier: -1, Format: formatCode(formats, i),
			})
		}
		be.Send(desc)
	}

	defer func() {
		if tx != 'I' { // a client that leaves in a transaction gives it up
			db.restore(before)
		}
	}()

	for {
		if err := be.Flush(); err != nil {
			return
		}
		msg, err := be.Receive()
		if err != nil {
			return
		}
		if _, isSync := msg.(*pgproto3.Sync); failed && !isSync {
			continue
		}
		switch msg := msg.(type) {
		case *pgproto3.Terminate:
			return
		case *pgproto3.Sync:
			failed = false
			be.Send(&pgproto3.ReadyForQuery{TxStatus: tx})

		case *pgproto3.Query: // begin, commit and rollback carry no parameters
			verb := strings.ToLower(msg.String)
			if err := db.fault("run", verb); err != nil {
				fail(err)
				if verb == "commit" { // a COMMIT that fails ends the transaction, undone
					db.restore(before)
					tx = 'I'
				}
			} else {
				tag := strings.ToUpper(verb)
				switch verb {
				case "begin":
					tx, before = 'T', db.snapshot()
				case "commit", "rollback":
					if verb == "rollback" || tx == 'E' {
						db.restore(before)
						tag = "ROLLBACK"
					}
					tx = 'I'
				default:
					db.t.Errorf("fake postgres: unexpected simple query %q", msg.String)
				}
				be.Send(&pgproto3.CommandComplete{CommandTag: []byte(tag)})
			}
			failed = false
			be.Send(&pgproto3.ReadyForQuery{TxStatus: tx})

		case *pgproto3.Parse:
			sql := strings.Join(strings.Fields(msg.Query), " ")
			sql = strings.NewReplacer("( ", "(", " )", ")").Replace(sql)
			st, err := db.parse(sql)
			if err == nil {
				err = db.fault("prepare", sql)
			}
			if err != nil {
				fail(err)
				continue
			}
			statements[msg.Name] = prepared{sql, st, slices.Clone(msg.ParameterOIDs)}
			be.Send(&pgproto3.ParseComplete{})

		case *pgproto3.Describe:
			if msg.ObjectType == 'P' {
				describeRows(bound.st, formats)
				continue
			}
			st := statements[msg.Name].st
			desc := &pgproto3.ParameterDescription{}
			for _, n := range slices.Sorted(maps.Keys(st.params)) {
				desc.ParameterOIDs = append(desc.ParameterOIDs, st.params[n])
			}
			be.Send(desc)
			describeRows(st, nil)

		case *pgproto3.Bind:
			bound, formats, args = statements[msg.PreparedStatement], slices.Clone(msg.ResultFormatCodes), map[int]any{}
			err := error(nil)
			if len(msg.Parameters) != len(bound.st.params) {
				err = sqlErrorf("08P01", "%d parameters bound, the statement has %d", len(msg.Parameters), len(bound.st.params))
			}
			for i, src := range msg.Parameters {
				if err != nil {
					break
				}
				want := bound.st.params[i+1]
				if i < len(bound.oids) && bound.oids[i] != 0 && bound.oids[i] != want {
					err = sqlErrorf("42804", "parameter $%d is of type %d, its place needs %d", i+1, bound.oids[i], want)
					break
				}
				args[i+1], err = db.decode(want, formatCode(msg.ParameterFormatCodes, i), slices.Clone(src))
			}
			if err != nil {
				fail(err)
				continue
			}
			be.Send(&pgproto3.BindComplete{})

		case *pgproto3.Execute:
			rows, err := db.run(bound.st, args)
			for _, row := range rows {
				out := &pgproto3.DataRow{}
				for i, c := range bound.st.outputs {
					var v []byte
					if row[c.name] != nil {
						var encErr error
						if v, encErr = db.types.Encode(c.oid, formatCode(formats, i), row[c.name], []byte{}); encErr != nil {
							db.t.Errorf("fake postgres: encode %s: %v", c.name, encErr)
						}
					}
					out.Values = append(out.Values, v)
				}
				be.Send(out)
			}
			if err == nil {
				err = db.fault("run", bound.sql)
			}
			if err != nil {
				fail(err)
				continue
			}
			tag := "INSERT 0 1"
			if bound.st.outputs != nil {
				tag = fmt.Sprintf("SELECT %d", len(rows))
			}
			be.Send(&pgproto3.CommandComplete{CommandTag: []byte(tag)})

		case *pgproto3.Close:
			delete(statements, msg.Name)
			be.Send(&pgproto3.CloseComplete{})

		default:
			db.t.Errorf("fake postgres: unexpected message %T", msg)
			return
		}
	}
}
