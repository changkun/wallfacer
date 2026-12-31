// The patches of the changes that no task has made, and of the pull requests.
import type { PullToReview, ShippingPull } from '../../src/api/types.gen';
import { added, changed } from '../diff';

const PATCHES: Record<string, () => string> = {
  'Name the port in the help': () => changed('internal/cli/cli.go', 18, '\n   agentlog stop\n   agentlog week\n   agentlog list\n-  agentlog serve\n+  agentlog serve                    the page of the week, on port 7171\n `\n'),
  'The week begins on Monday in every zone': () => changed('internal/report/week_test.go', 30, '\n }\n \n+func TestWeekBeginsOnMondayInEveryZone(t *testing.T) {\n+\tfor _, name := range []string{"UTC", "Pacific/Auckland", "America/Los_Angeles"} {\n+\t\tzone, err := time.LoadLocation(name)\n+\t\tif err != nil {\n+\t\t\tt.Fatal(err)\n+\t\t}\n+\t\tif day := WeekStart(time.Date(2026, 3, 8, 23, 30, 0, 0, zone)).Weekday(); day != time.Monday {\n+\t\t\tt.Errorf("%s: the week begins on %s", name, day)\n+\t\t}\n+\t}\n+}\n'),
  'Add up a month as a week, with one line for each week and the sum below': () => added('internal/report/month.go', 'package report\n\nimport "time"\n\n// weeksOf gives the first day of each week that a month touches.\nfunc weeksOf(month time.Time) []time.Time {\n\tfirst := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, month.Location())\n\tvar weeks []time.Time\n\tfor week := WeekStart(first); week.Before(first.AddDate(0, 1, 0)); week = week.AddDate(0, 0, 7) {\n\t\tweeks = append(weeks, week)\n\t}\n\treturn weeks\n}\n'),
  'An entry that runs past midnight belongs to both days': () => changed('internal/report/week.go', 34, '\n \tfor _, e := range all {\n-\t\tif e.Start.Before(from) || !e.Start.Before(to) {\n+\t\tstart, end := e.Start, e.End\n+\t\tif e.Running() {\n+\t\t\tend = now\n+\t\t}\n+\t\tif start.Before(from) {\n+\t\t\tstart = from\n+\t\t}\n+\t\tif end.After(to) {\n+\t\t\tend = to\n+\t\t}\n+\t\tif !end.After(start) {\n \t\t\tcontinue\n \t\t}\n-\t\ttotals[e.Project] += e.Length(now)\n+\t\ttotals[e.Project] += end.Sub(start)\n \t}\n'),
  'Update the Go toolchain': () => changed('go.mod', 1, '\n module example.com/agentlog\n \n-go 1.26.3\n+go 1.27.5\n'),
  'Take the project from the folder': () => changed('internal/cli/cli.go', 82, '\n func start(args []string, out io.Writer) error {\n+\t// An agent works in the folder of its project.\n+\tif dir, err := os.Getwd(); len(args) == 0 && err == nil {\n+\t\targs = []string{filepath.Base(dir)}\n+\t}\n \tif len(args) == 0 {\n \t\treturn errors.New("start needs the name of a project")\n \t}\n'),
  'How to go back to an earlier copy': () => changed('docs/usage.md', 12, '\n The entries are in `~/.agentlog/entries.json`. `AGENTLOG_FILE` names another file.\n+The ten copies before it are beside it, see [Copies](backup.md).\n'),
  'A running entry survives a restart': () => changed('internal/entries/store.go', 88, '\n func (s *Store) save() error {\n+\tif err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {\n+\t\treturn err\n+\t}\n \tdata, err := json.MarshalIndent(s.entries, "", "  ")\n'),
  'Round the hours to a quarter': () => changed('internal/report/week.go', 46, '\n \trows := make([]Row, 0, len(totals))\n \tfor project, total := range totals {\n-\t\trows = append(rows, Row{project, total})\n+\t\trows = append(rows, Row{project, total.Round(15 * time.Minute)})\n \t}\n'),
};

/** The pull requests that are open. A title is here where the board has the recorded task in another state. */
export const PULLS: Record<number, { title?: string; text: string; diff: () => string }> = {
  36: { text: 'Changes the version of Go from 1.26.3 to 1.27.5.', diff: PATCHES['Update the Go toolchain'] },
  41: {
    title: 'List the entries of one project',
    text: '`agentlog list <project>` prints only the entries of that project. Without a name it prints all, as before.',
    diff: () => changed('internal/cli/cli.go', 92, '\n-func list(_ []string, out io.Writer) error {\n+func list(args []string, out io.Writer) error {\n \tstore, err := open()\n \tif err != nil {\n \t\treturn err\n \t}\n \tfor _, e := range store.All() {\n+\t\tif len(args) > 0 && e.Project != args[0] {\n+\t\t\tcontinue\n+\t\t}\n \t\tfmt.Fprintf(out, "%s  %-12s %8s  %s\\n", e.Start.Format("2006-01-02 15:04"), e.Project, e.Length(time.Now()).Round(time.Minute), e.Note)\n'),
  },
  42: {
    title: 'Show the hours of each day on the page',
    text: 'The page of the week shows the hours of each day below the projects.',
    diff: () => changed('web/app.js', 14, '\n   }));\n }\n \n+// Shows the hours of each day, with a bar beside them.\n+async function showDays() {\n+  const days = await (await fetch(\'/api/days\')).json();\n+  document.querySelector(\'#days\').replaceChildren(...days.map(({ day, hours }) => {\n+    const line = document.createElement(\'li\');\n+    line.textContent = `${day} ${hours.toFixed(2)} h`;\n+    return line;\n+  }));\n+}\n+\n showWeek();\n+showDays();\n'),
  },
};

export const patchOf = (title: string): string => (PATCHES[title] ?? Object.values(PULLS).find((pull) => pull.title === title)?.diff)?.() ?? '';

export function pullToReview({ number, title, url, author, head }: ShippingPull): PullToReview {
  const { text, diff } = PULLS[number] ?? { text: '', diff: () => '' };
  return { number, title, url, author, text, head, mine: author === 'changkun', diff: diff() };
}
