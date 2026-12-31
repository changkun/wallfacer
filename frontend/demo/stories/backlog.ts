// What agents do for the tasks that are on the board when the demo is opened.
import type { Part, Work } from '../agent';
import { added, changed } from '../diff';

const TESTS = 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/api\t0.201s\nok  \tagentlog/internal/cli\t0.094s\nok  \tagentlog/internal/entries\t0.040s\nok  \tagentlog/internal/report\t0.031s';

const IMPORT = `package cli

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"time"
)

// importFile reads entries that another program has exported: project, start and end.
func importFile(args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("import needs the name of a file")
	}
	file, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer file.Close()
	store, err := open()
	if err != nil {
		return err
	}
	lines, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return err
	}
	unread := 0
	for _, line := range lines {
		start, end, ok := times(line)
		if !ok {
			unread++
			continue
		}
		if err := store.Add(line[0], start, end); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "read %d entries, %d lines could not be read\\n", len(lines)-unread, unread)
	return nil
}

func times(line []string) (start, end time.Time, ok bool) {
	if len(line) < 3 {
		return start, end, false
	}
	start, from := time.Parse(time.RFC3339, line[1])
	end, to := time.Parse(time.RFC3339, line[2])
	return start, end, from == nil && to == nil && end.After(start)
}
`;

/** Read entries from a CSV file */
export const importing: Work = {
  steps: [
    { read: 'internal/cli/cli.go' }, { read: 'internal/entries/store.go' },
    { say: 'The store can only begin and stop an entry now. I add one that is over already.' },
    { edit: 'internal/entries/store.go', from: 'func (s *Store) save() error {', to: 'func (s *Store) Add(project string, start, end time.Time) error {' },
    { write: 'internal/cli/import.go', text: IMPORT },
    { run: 'go test ./internal/cli', about: 'Run the tests of the commands', gives: '--- FAIL: TestImport (0.00s)\n    import_test.go:22: 1 line could not be read, want 2\nFAIL', fails: true },
    { say: 'A line that ends before it begins has to count as unread, too.' },
    { edit: 'internal/cli/import.go', from: 'from == nil && to == nil', to: 'from == nil && to == nil && end.After(start)' },
    { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: '`agentlog import <file>` reads entries from a CSV file with the columns project, start and end.\n\nIt says at the end how many lines it could not read: those without three columns, with a time that is no time, or that end before they begin. The others are read all the same.',
  commit: 'cli: read entries from a CSV file',
  diff: () => [
    changed('internal/cli/cli.go', 21, '\n \tcase "login":\n \t\treturn login\n+\tcase "import":\n+\t\treturn importFile\n \tcase "serve":\n \t\treturn serve\n'),
    added('internal/cli/import.go', IMPORT),
    changed('internal/entries/store.go', 86, '\n \treturn *last, s.save()\n }\n \n+// Add puts an entry that is over among the others.\n+func (s *Store) Add(project string, start, end time.Time) error {\n+\ts.entries = append(s.entries, Entry{Project: project, Start: start, End: end})\n+\tsort.SliceStable(s.entries, func(i, j int) bool { return s.entries[i].Start.Before(s.entries[j].Start) })\n+\treturn s.save()\n+}\n+\n func (s *Store) save() error {\n'),
  ].join(''),
  evidence: [
    { says: 'Entries of another program are read.', by: 'test', run: 'go test -run TestImport ./internal/cli', before: '--- FAIL: TestImport (0.00s)\nFAIL', after: 'ok  \tagentlog/internal/cli\t0.094s' },
    { says: 'The number of lines that could not be read is printed.', by: 'output', run: 'go run . import testdata/old.csv', after: 'read 41 entries, 2 lines could not be read' },
  ],
};

/** Sign in on the page */
export const signInOnPage: Work = {
  steps: [
    { read: 'web/app.js' }, { read: 'internal/oauth/devicecode.go' }, { search: 'HandleFunc', in: 'internal/api' },
    { say: 'The page asks the server for the code, and the server waits for the token. So the token never reaches the browser.' },
    { edit: 'internal/api/server.go', from: 'mux.Handle("GET /"', to: 'mux.HandleFunc("POST /api/sign-in"' },
    { edit: 'web/index.html', from: '<h1>This week</h1>', to: '<p id="account"></p>' },
    { edit: 'web/app.js', from: 'showWeek();', to: 'showAccount();' },
    { run: 'go test ./internal/api', about: 'Run the tests of the API', gives: 'ok  \tagentlog/internal/api\t0.233s' },
    { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: 'The page has a button **Sign in**. It shows the code and the address on which to type it.\n\nOnce somebody is signed in, the page shows their name and **Sign out**, which does the same as `agentlog logout`. The token stays with the server and never reaches the browser.',
  commit: 'web: sign in on the page',
  diff: () => [
    changed('internal/api/server.go', 39, '\n \t\tw.WriteHeader(http.StatusCreated)\n \t})\n+\tmux.HandleFunc("GET /api/account", account)\n+\tmux.HandleFunc("POST /api/sign-in", signIn)\n+\tmux.HandleFunc("POST /api/sign-out", signOut)\n \tmux.Handle("GET /", http.FileServerFS(web.Files))\n \treturn mux\n }\n'),
    changed('web/index.html', 9, '\n <body>\n   <main>\n+    <p id="account"></p>\n     <h1>This week</h1>\n     <table id="week"></table>\n'),
    changed('web/app.js', 14, '\n   }));\n }\n \n+// Shows who is signed in, or the button that begins with a code.\n+async function showAccount() {\n+  const { name, code, address } = await (await fetch(\'/api/account\')).json();\n+  const button = document.createElement(\'button\');\n+  button.textContent = name ? \'Sign out\' : \'Sign in\';\n+  button.onclick = async () => {\n+    await fetch(name ? \'/api/sign-out\' : \'/api/sign-in\', { method: \'POST\' });\n+    showAccount();\n+  };\n+  const says = name || (code ? `Type ${code} at ${address}` : \'\');\n+  document.querySelector(\'#account\').replaceChildren(says, \' \', button);\n+}\n+\n showWeek();\n+showAccount();\n'),
  ].join(''),
  evidence: [
    { says: 'The button starts the same sign-in as `agentlog login` and shows the code.', by: 'test', run: 'go test -run TestSignIn ./internal/api', after: 'ok  \tagentlog/internal/api\t0.233s' },
    { says: 'Once somebody is signed in, the page shows their name.', by: 'output', run: 'curl localhost:7171/api/account', after: '{"name":"Changkun"}' },
  ],
};

/** Report of the month */
export const month: Work = {
  steps: [
    { read: 'internal/report/week.go' }, { read: 'internal/cli/week.go' },
    { say: 'The sum of a week works for any two times, so a month only needs its first and last day.' },
    { write: 'internal/report/month.go', text: 'package report' }, { edit: 'internal/cli/cli.go', from: 'case "week":', to: 'case "month":' },
    { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: '`agentlog month` adds up this month by project, and `agentlog month 2026-02` an earlier one.\n\nAnything that is no month gets one sentence with an example.',
  commit: 'report: add up a month',
  diff: () => [
    changed('internal/cli/cli.go', 29, '\n \tcase "week":\n \t\treturn week\n+\tcase "month":\n+\t\treturn month\n \tcase "list":\n \t\treturn list\n'),
    added('internal/report/month.go', 'package report\n\nimport (\n\t"time"\n\n\t"example.com/agentlog/internal/entries"\n)\n\n// Month adds up the month that at is in, the project with the most hours first.\nfunc Month(all []entries.Entry, at, now time.Time) []Row {\n\tfrom := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, at.Location())\n\treturn between(all, from, from.AddDate(0, 1, 0), now)\n}\n'),
  ].join(''),
  evidence: [{ says: 'An earlier month can be named.', by: 'output', run: 'go run . month 2026-02', after: 'website       61.25 h\napp, iPhone   40.50 h' }],
};

/** Sign out and forget the token. Its agent is at work when the demo is opened, so only the end is here. */
export const signOut: Work = {
  steps: [
    { end: 'toolu_0022', gives: 'ok  \tagentlog/internal/cli\t4.402s\nok  \tagentlog/internal/oauth\t3.118s' },
    { say: 'All 50 runs pass. The command is missing in the docs.' },
    { edit: 'docs/usage.md', from: '| `agentlog start <project> [note]` |', to: '| `agentlog logout` |' },
    { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: '`agentlog logout` tells the identity server that the token is no longer used, and removes it from this computer.\n\nWithout a network it removes the token all the same and says that the server could not be told. A second time it does nothing. `docs/usage.md` has the command.',
  commit: 'cli: sign out and forget the token',
  diff: (before) => before + changed('docs/usage.md', 5, '\n | `agentlog login` | Signs you in. It shows a code to type on any device. |\n+| `agentlog logout` | Signs you out, here and at the server. |\n | `agentlog start <project> [note]` | Starts an entry. A running one is stopped first. |\n | `agentlog stop` | Stops the running entry. |\n'),
  evidence: [
    { says: 'The token is removed from this computer.', by: 'test', run: 'go test -run TestLogout ./internal/cli', after: 'ok  \tagentlog/internal/cli\t0.088s' },
    { says: 'Signing out twice is no error.', by: 'test', run: 'go test -run TestLogoutTwice ./internal/cli', after: 'ok  \tagentlog/internal/cli\t0.061s' },
  ],
  seconds: 10,
};

/** Add up the hours by tag */
export const byTag: Work = {
  steps: [
    { read: 'internal/report/tags.go' }, { say: 'The sum by tag is there from the first try. What is missing is the option of the command.' },
    { edit: 'internal/cli/week.go', from: 'func week(_ []string', to: 'func week(args []string' }, { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: '`agentlog week --by tag` adds up the hours by the tags in the notes. An entry with two tags counts for both, and one without a tag stands under `no tag`.',
  commit: 'report: add up the hours by tag',
  evidence: [{ says: 'The hours are added up by tag.', by: 'test', run: 'go test -run TestByTag ./internal/report', after: 'ok  \tagentlog/internal/report\t0.030s' }],
};

export const SIGN_OUT = '33333333-3333-4333-8333-333333333333';
/** What the recording has begun last for it, and what its agent does while that runs. */
export const FIFTY_RUNS = 'go test -race -count=50 ./...';
export const whileRunning: Part = {
  steps: [
    { say: 'The runs take a while. Meanwhile I look at what else uses the token.' },
    { search: 'token.json', in: 'internal' }, { read: 'internal/oauth/file.go' }, { read: 'internal/api/server.go' },
    { search: 'Revoke', in: 'internal' }, { read: 'internal/cli/auth_test.go' },
    { run: 'go vet ./internal/cli', about: 'Look for mistakes in the commands', gives: '' },
    { say: 'Nothing else keeps it. The docs come next.' },
    { read: 'docs/usage.md' }, { search: 'login', in: 'docs' }, { read: 'README.md' },
  ],
  seconds: 45,
};
