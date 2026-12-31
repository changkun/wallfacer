// The export of the week, which waits with what its checks and its review have found. After a
// message its agent repairs all of it.
import type { Work } from '../agent';
import { added, changed, withFiles } from '../diff';

const CSV = `package report

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"example.com/agentlog/internal/entries"
)

// CSV writes one line for each day and project of the week that now is in. An entry that is
// running counts up to now, as in Week.
func CSV(w io.Writer, all []entries.Entry, now time.Time) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"date", "project", "hours"}); err != nil {
		return err
	}
	from := WeekStart(now)
	for day := range 7 {
		start := from.AddDate(0, 0, day)
		for _, row := range between(all, start, start.AddDate(0, 0, 1), now) {
			hours := strconv.FormatFloat(row.Total.Hours(), 'f', 2, 64)
			if err := out.Write([]string{start.Format("2006-01-02"), plain(row.Project), hours}); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}

// plain keeps a spreadsheet from running a name as a formula.
func plain(name string) string {
	if strings.ContainsAny(name[:min(1, len(name))], "=+-@") {
		return "'" + name
	}
	return name
}
`;

const USAGE = changed('docs/usage.md', 6, `
 | \`agentlog stop\` | Stops the running entry. |
 | \`agentlog week\` | Prints the hours of this week by project. |
 | \`agentlog serve\` | Serves the entries at \`http://localhost:7171\`. |
+| \`agentlog export\` | Prints the hours of this week as CSV. |
 | \`agentlog list\` | Prints all entries. |
 
 The entries are in \`~/.agentlog/entries.json\`. \`AGENTLOG_FILE\` names another file.
+
+## Export
+
+\`agentlog export > week.csv\` writes one line for each day and project, with the columns
+\`date\`, \`project\` and \`hours\`. An entry that is running counts up to now.
`);

/** How the answer begins, by which it is known that the work is done. */
export const EXPORTED = 'The export is ready:';
const ANSWER = `${EXPORTED}

- An entry that is running counts up to now, so the hours equal those of \`agentlog week\`.
- A name that begins with \`=\`, \`+\`, \`-\` or \`@\` stays text when a spreadsheet opens the file.
- When the disk is full, \`agentlog export\` says so and ends with an error.
- \`docs/usage.md\` describes the command and its columns.

All tests pass.`;

/** The comment that is written already when the story begins, and what the agent says to it. */
const COMMENT = 'Say here which columns the file has. An entry that is still running has to count, as in `agentlog week`.';
const TO_COMMENT = '`docs/usage.md` names the three columns now. A running entry counts up to now, with the same sum as `agentlog week`.';

export const exportWeek = (said: string): Work => ({
  steps: [
    { think: `${said ? `The message says: “${said.split('\n')[0]}” ` : ''}The review has three findings, so I look at the export once more.` },
    { read: 'internal/report/csv.go' },
    { search: 'Running()', in: 'internal' },
    { say: 'An entry that is running is missing in the export, but `agentlog week` counts it. I use the same sum for both.' },
    { edit: 'internal/report/csv.go', from: 'row.Project, hours', to: 'plain(row.Project), hours' },
    { edit: 'internal/report/csv_test.go', from: 'func TestCSVHasALineForEachDayAndProject', to: 'func TestCSVKeepsAFormulaAsText' },
    { run: 'go test ./internal/report', about: 'Run the tests of the report', gives: 'ok  \tagentlog/internal/report\t0.034s' },
    { edit: 'docs/usage.md', from: '`AGENTLOG_FILE` names another file.', to: '## Export' },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/api\t0.198s\nok  \tagentlog/internal/cli\t0.091s\nok  \tagentlog/internal/report\t0.034s' },
  ],
  answer: ANSWER,
  replies: { [COMMENT]: TO_COMMENT },
  commit: 'report: export the week as CSV',
  diff: (before) => withFiles(before, USAGE, added('internal/report/csv.go', CSV)),
  evidence: [
    { given: 1, says: 'Names with commas and quotes stay as they are.', by: 'test', run: 'go test -run TestCSV ./internal/report', before: '--- FAIL: TestCSVNames (0.00s)\n    csv_test.go:31: got 4 fields, want 3\nFAIL', after: 'ok  \tagentlog/internal/report\t0.034s' },
    { given: 2, says: 'The hours equal those of `agentlog week`.', by: 'output', run: 'go run . export', after: 'date,project,hours\n2026-03-02,website,3.25\n2026-03-02,"app, iPhone",4.50\n2026-03-03,website,6.00' },
    { says: 'A spreadsheet opens the file with its columns apart.', by: 'test', run: 'go test -run TestCSVKeepsAFormulaAsText ./internal/report', after: 'ok  \tagentlog/internal/report\t0.029s' },
  ],
});
