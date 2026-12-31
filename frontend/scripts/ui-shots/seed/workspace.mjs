// The workspace of the demo: a small program in git, with the commits that the
// tasks made and the unfinished work of those that wait. Each commit copies a
// folder of project/ over the last state and then changes lines of it. The Go
// files there end in .txt, because the Go tools of this repository would take
// them for its own.
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { TASK } from '../ids.mjs';
import { dateOf, day, minutesAgo } from './clock.mjs';

const here = dirname(fileURLToPath(import.meta.url));

/** The person whose workspace it is. */
export const ADA = { name: 'Ada', email: 'ada@example.com' };

const command = (name, before) => ['internal/cli/cli.go', `\tcase "${before}":`, `\tcase "${name}":\n\t\treturn ${name}\n\tcase "${before}":`];
const usage = (before, line) => ['docs/usage.md', `| \`agentlog ${before}`, `${line}\n| \`agentlog ${before}`];

// `key` is what tasks.mjs finds the commit of a task by. A change is a file, a
// text in it, and what stands there afterwards.
const HISTORY = [
  { at: day(24, '16:40'), subject: 'agentlog: start, stop and list entries', folder: '01-start' },
  { at: day(22, '09:30'), subject: 'specs: what agentlog is to become', specs: 'done' },
  { key: 'week', at: day(20, '11:02'), subject: 'report: the hours of a week by project', folder: '02-report', change: [command('week', 'list'), usage('list', '| `agentlog week` | Prints the hours of this week by project. |')] },
  {
    key: 'restart', at: day(17, '14:26'), subject: 'entries: a running entry survives a restart',
    change: [
      ['internal/entries/store.go', '\treturn s, json.Unmarshal(data, &s.entries)\n', `	if err := json.Unmarshal(data, &s.entries); err != nil {
		return nil, err
	}
	s.running = len(s.entries) > 0 && s.entries[len(s.entries)-1].Running()
	return s, nil
`],
      ['internal/entries/store_test.go', 'func TestStopWithNothingRunning', `func TestARunningEntrySurvivesARestart(t *testing.T) {
	s, path := newStore(t)
	if err := s.Start("website", "", nine); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.Stop(nine.Add(time.Hour)); err != nil {
		t.Errorf("Stop after a restart: %v", err)
	}
}

func TestStopWithNothingRunning`],
    ],
  },
  { key: 'api', at: day(14, '10:48'), subject: 'api: serve the entries over HTTP', folder: '04-api', change: [command('serve', 'start'), usage('list', '| `agentlog serve` | Serves the entries at `http://localhost:7171`. |')] },
  {
    key: 'limit', at: day(12, '17:05'), subject: 'api: a request has at most 64 kB',
    change: [
      ['internal/api/server.go', '// Handler answers', '// maxBody is far more than an entry needs.\nconst maxBody = 64 << 10\n\n// Handler answers'],
      ['internal/api/server.go', 'json.NewDecoder(r.Body)', 'json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))'],
      ['internal/api/server_test.go', 'func TestPostWithoutAProject', `func TestPostOfALargeBody(t *testing.T) {
	body := \`{"project": "\` + strings.Repeat("x", maxBody) + \`"}\`
	if w := post(t, body); w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestPostWithoutAProject`],
    ],
  },
  {
    key: 'page', at: day(9, '15:31'), subject: 'web: a page with the hours of this week', folder: '06-web',
    change: [
      ['Makefile', '.PHONY: build test\n', '.PHONY: build dev test\n'],
      ['Makefile', 'test:\n', '# The page with a week to try, without the rest of agentlog.\ndev:\n\tnode web/dev.mjs\n\ntest:\n'],
      ['internal/api/server.go', '\treturn mux\n', '\tmux.Handle("GET /", http.FileServerFS(web.Files))\n\treturn mux\n'],
      ['internal/api/server.go', '\t"example.com/agentlog/internal/report"\n', '\t"example.com/agentlog/internal/report"\n\t"example.com/agentlog/web"\n'],
    ],
  },
  {
    key: 'backup', at: day(7, '11:54'), subject: 'entries: keep a copy of the file before each change', folder: '07-backup',
    change: [['internal/entries/store.go', '\treturn os.WriteFile(s.path', '\tif err := backUp(s.path, time.Now()); err != nil {\n\t\treturn err\n\t}\n\treturn os.WriteFile(s.path']],
  },
  { key: 'client', at: day(4, '16:18'), subject: 'oauth: a client of the identity server', folder: '08-oauth' },
  {
    key: 'rounding', at: day(3, '10:09'), subject: 'report: round the hours to a quarter',
    change: [
      ['internal/report/week.go', 'Row{project, total}', 'Row{project, total.Round(15 * time.Minute)}'],
      ['internal/report/week_test.go', 'func TestWeekStartsOnMonday', `func TestWeekRoundsToAQuarter(t *testing.T) {
	rows := Week([]entries.Entry{entry("website", 0, 52*time.Minute)}, noon)
	if rows[0].Total != 45*time.Minute {
		t.Errorf("Total = %s, want 45m", rows[0].Total)
	}
}

func TestWeekStartsOnMonday`],
    ],
  },
  { key: TASK.restore, at: day(1, '15:12'), subject: 'docs: how to go back to an earlier copy', folder: '10-restore' },
  {
    at: day(1, '17:35'), subject: 'specs: the sign-in and what comes after it', specs: 'all',
    change: [['README.md', '- [specs/README.md]', '- [specs/api/sign-in.md](specs/api/sign-in.md) has how the sign-in works.\n- [specs/README.md]']],
  },
  {
    key: TASK.links, at: minutesAgo(256), subject: 'docs: the link to the spec of the sign-in',
    change: [['README.md', '[specs/api/sign-in.md](specs/api/sign-in.md)', '[specs/api/device-sign-in.md](specs/api/device-sign-in.md)']],
  },
  {
    key: TASK.signIn, at: minutesAgo(131), subject: 'oauth: sign in with a device code', folder: '12-device',
    change: [command('login', 'serve'), usage('start', '| `agentlog login` | Signs you in. It shows a code to type on any device. |')],
  },
];

// What the tasks that are not done yet have changed in their working copy.
const WORK = {
  [TASK.csv]: {
    from: 'docs: the link to the spec of the sign-in', folder: 'task-export',
    change: [
      command('export', 'list'), usage('list', '| `agentlog export` | Prints the hours of this week as CSV. |'),
      ['internal/report/week.go', '\tfrom := WeekStart(now)\n\ttotals', `	return between(all, WeekStart(now), now, now)
}

// between adds up the entries that began from one time to another.
func between(all []entries.Entry, from, to, now time.Time) []Row {
	totals`],
      ['internal/report/week.go', 'if e.Start.Before(from) {', 'if e.Start.Before(from) || !e.Start.Before(to) {'],
    ],
  },
  [TASK.running]: {
    from: 'oauth: sign in with a device code',
    change: [
      ['internal/api/server.go', '\tmux.HandleFunc("POST /api/entries"', `	mux.HandleFunc("GET /api/running", func(w http.ResponseWriter, _ *http.Request) {
		all := store.All()
		if len(all) == 0 || !all[len(all)-1].Running() {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		answer(w, http.StatusOK, all[len(all)-1])
	})
	mux.HandleFunc("POST /api/entries"`],
      ['web/dev.mjs', 'const API = {\n', "const API = {\n  '/api/running': { project: 'website', start: new Date(Date.now() - 80 * 60_000) },\n"],
      ['web/index.html', '    <h1>This week</h1>\n', '    <p id="running" hidden></p>\n    <h1>This week</h1>\n'],
      ['web/style.css', 'td:last-child {', '#running {\n  font-weight: 600;\n}\n\ntd:last-child {'],
      ['web/app.js', '\nshowWeek();\n', `
// Says what is running and for how long, once a minute.
async function showRunning() {
  const res = await fetch('/api/running');
  const line = document.querySelector('#running');
  line.hidden = res.status === 204;
  if (line.hidden) return;
  const { project, start } = await res.json();
  const minutes = Math.floor((Date.now() - new Date(start)) / 60_000);
  line.textContent = \`\${project}, for \${Math.floor(minutes / 60)} h \${minutes % 60} min\`;
}

showWeek();
showRunning();
setInterval(showRunning, 60_000);
`],
    ],
  },
  [TASK.signOut]: {
    from: 'oauth: sign in with a device code', folder: 'task-sign-out',
    change: [
      command('logout', 'serve'),
      ['internal/cli/auth.go', '\t"context"\n', '\t"context"\n\t"errors"\n'],
      ['internal/cli/auth.go', 'func login(', `// logout forgets the token. It is no error when there is none.
func logout(_ []string, out io.Writer) error {
	if err := os.Remove(tokenFile()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Fprintln(out, "You are signed out.")
	return nil
}

func login(`],
    ],
  },
  [TASK.tags]: { from: 'oauth: sign in with a device code', folder: 'task-tags' },
};

const each = (dir) => readdirSync(dir, { recursive: true, withFileTypes: true }).filter((f) => f.isFile()).map((f) => join(f.parentPath, f.name));

/** Copies a folder of project/ over dir. */
function lay(folder, dir) {
  const from = join(here, 'project', folder);
  for (const file of each(from)) {
    const to = join(dir, file.slice(from.length).replace(/\.txt$/, ''));
    mkdirSync(dirname(to), { recursive: true });
    cpSync(file, to);
  }
}

function change(dir, edits = []) {
  for (const [file, old, text] of edits) {
    const path = join(dir, file);
    const before = readFileSync(path, 'utf8');
    if (!before.includes(old)) throw new Error(`${file} has no ${JSON.stringify(old)}`);
    writeFileSync(path, before.replace(old, () => text));
  }
}

/** Runs git in dir as Ada, without the settings of this computer. */
export function git(dir, args, at) {
  const when = at && { GIT_AUTHOR_DATE: at.toISOString(), GIT_COMMITTER_DATE: at.toISOString() };
  return execFileSync('git', ['-C', dir, ...args], {
    encoding: 'utf8',
    env: { PATH: process.env.PATH, HOME: dir, GIT_CONFIG_NOSYSTEM: '1', GIT_AUTHOR_NAME: ADA.name, GIT_AUTHOR_EMAIL: ADA.email, GIT_COMMITTER_NAME: ADA.name, GIT_COMMITTER_EMAIL: ADA.email, ...when },
  }).trim();
}

/** Writes the specs, those that are done or all of them. `{{day 3}}` in them is the date three days ago. */
function writeSpecs(dir, onlyDone) {
  const from = join(here, 'specs');
  for (const file of each(from)) {
    const text = readFileSync(file, 'utf8')
      .replace(/\{\{day (\d+)\}\}/g, (_, ago) => dateOf(day(Number(ago), '12:00')))
      .replace(/\{\{task (\w+)\}\}/g, (_, name) => TASK[name]);
    if (onlyDone && /^status: (?!complete|archived)/m.test(text)) continue;
    const to = join(dir, 'specs', file.slice(from.length));
    mkdirSync(dirname(to), { recursive: true });
    writeFileSync(to, text);
  }
}

/** Writes the repository into dir. Returns its commits, the first one first. */
export function writeWorkspace(dir) {
  for (const name of readdirSync(dir)) rmSync(join(dir, name), { recursive: true, force: true });
  git(dir, ['init', '-q', '-b', 'main']);
  // For what the server commits when somebody tries the demo.
  git(dir, ['config', 'user.name', ADA.name]);
  git(dir, ['config', 'user.email', ADA.email]);
  const commits = [];
  for (const { key, at, subject, folder, change: edits, specs } of HISTORY) {
    if (folder) lay(folder, dir);
    change(dir, edits);
    if (specs) writeSpecs(dir, specs === 'done');
    git(dir, ['add', '-A']);
    git(dir, ['commit', '-q', '-m', subject], at);
    commits.push({ key, at, subject, hash: git(dir, ['rev-parse', 'HEAD']), parent: commits.at(-1)?.hash });
  }
  return commits;
}

/** Sets up the working copies of the tasks that are not done, below `home`. */
export function writeWorkingCopies(dir, commits, home) {
  const copies = {};
  for (const [task, { from, folder, change: edits }] of Object.entries(WORK)) {
    const base = commits.find((c) => c.subject === from).hash;
    const path = join(home, task, basename(dir));
    const branch = `task/${task.slice(0, 8)}`;
    mkdirSync(dirname(path), { recursive: true });
    git(dir, ['worktree', 'add', '-q', '-b', branch, path, base]);
    if (folder) lay(folder, path);
    change(path, edits);
    copies[task] = { path, branch, base };
  }
  return copies;
}
