// The tasks of the demo: the work of three weeks on agentlog. Each is a story that
// write-task.mjs turns into the files of the server. `at` is when it was made,
// the minutes of its turns say how long the agents worked, and `pause` how long
// the task then waited for its user. A turn that is `beside` began with the one
// before it. `files` came with its prompt: the name of each and what is in it.
// `evidence` is what its agent shows for each requirement; a picture is a file in evidence/.
// `hooks` are what the workspace has run on its work, a command or an agent that answers.
// `review` is what other agents have found in it, each with a turn and a vote.
// `pull` is the number of the pull request that its work is in, or was merged with.
//
// A step is a kind and its parts: ['say', text], ['read', file], ['search', text,
// folder], ['run', command, what it is for], ['edit', file, old, new],
// ['write', file, text], ['think', text, tokens], and ['prints', text] or
// ['fails', text] for what the tool before it answered.
import { readFileSync } from 'node:fs';
import { ROUTINE, TASK } from '../ids.mjs';
import { day, later, minutesAgo } from './clock.mjs';
import { MODEL } from './write-task.mjs';

const text = (name) => readFileSync(new URL(`./texts/${name}.md`, import.meta.url), 'utf8').trim();
const TESTS = ['run', 'go test ./...', 'Run all tests'];
const PASSED = ['prints', 'ok  \tagentlog/internal/cli\t0.412s\nok  \tagentlog/internal/oauth\t0.040s\nok  \tagentlog/internal/entries\t0.187s'];

const FORMULA = { file: 'internal/report/csv.go', line: 22, says: 'The name of a project that begins with `=` runs as a formula when a spreadsheet opens the file.' };

const TODAY = [
  {
    id: TASK.signIn, title: 'Sign in with a device code', status: 'done', pull: 38, at: minutesAgo(205), prompt: text('sign-in-prompt'), criteria: text('sign-in-criteria'),
    tags: ['cli', 'priority:high'], fields: { spec_source_path: 'specs/api/device-sign-in.md', budget: { minutes: 45, cost_usd: 5 } },
    evidence: [
      { given: 1, says: '`slow_down` makes the interval five seconds longer each time.', by: 'test', run: 'go test -run TestPollTokenSlowsDown ./internal/oauth', before: '--- FAIL: TestPollTokenSlowsDown (5.00s)\n    devicecode_test.go:64: waited 5s, want 10s\nFAIL', after: 'ok  \tagentlog/internal/oauth\t0.040s' },
      { given: 2, says: 'An expired code ends with a sentence that says what to do.', by: 'output', run: 'go run . login', after: 'Open https://id.example/device and enter WDJB-MJHT\n\nThe code has expired. Run `agentlog login` again to get a new one.' },
      { given: 3, says: 'The tests cover the three refusals and do not wait for real.', by: 'test', run: 'go test -count=20 ./internal/oauth', after: 'ok  \tagentlog/internal/oauth\t0.802s' },
      { given: 4, says: 'Neither the token nor the device code is printed.', by: 'output', run: 'go run . login | grep -c "$(jq -r .token ~/.agentlog/token.json)"', after: '0' },
    ],
    // As an earlier version tested work, whose test is kept as a hook.
    hooks: [{ name: 'Test', outcome: 'passed', answers: text('sign-in-test') }],
    turns: [
      {
        minutes: 26, cost: 1.86, pause: 14, answer: text('sign-in-answer-1'),
        steps: [
          ['think', 'The spec asks for a **device code**. I have to see what the client of the identity server can do before I add to it.', 249],
          ['say', 'I will read the spec and the client that is there already.'],
          ['read', 'specs/api/device-sign-in.md'], ['read', 'internal/oauth/client.go'], ['search', 'Fprint', 'internal/cli'],
          ['say', 'The client can already send a form and read a refusal. What is missing is the code and the loop that asks for the token.'],
          ['think', 'RFC 8628 says that `slow_down` adds five seconds to the interval, for good.', 610],
          ['write', 'internal/oauth/devicecode.go', 'package oauth\n\n// PollToken asks for the token until the person has entered the code.\nfunc (c *Client) PollToken(ctx context.Context, code DeviceCode) (Token, error) {\n\tinterval := code.Interval\n\tfor {\n\t\ttime.Sleep(interval)\n\t}\n}\n'], ['write', 'internal/oauth/devicecode_test.go', 'package oauth'],
          ['run', 'go test ./internal/oauth', 'Run the tests of the sign-in'],
          ['fails', '--- FAIL: TestPollTokenSlowsDown (5.00s)\n    devicecode_test.go:64: waited 5s, want 10s\nFAIL'],
          ['edit', 'internal/oauth/devicecode.go', 'interval = 5 * time.Second', 'interval += 5 * time.Second'],
          ['run', 'go test ./internal/oauth', 'Run the tests of the sign-in again'],
          ['write', 'internal/cli/auth.go', 'package cli'], ['edit', 'internal/cli/cli.go', 'case "serve":', 'case "login":'],
          TESTS, PASSED,
        ],
        phases: [
          ['Read the spec and the client', 'The client of the identity server could already send a form and read a refusal.'],
          ['Ask for the code and the token', 'Added the request for a code and the loop that waits for the token.'],
          ['Add the command', 'agentlog login prints the address and the code and saves the token.'],
        ],
      },
      {
        reply: 'Yes, replace the waiting in the tests. They should not take seconds.', minutes: 14, cost: 0.74, pause: 4, answer: text('sign-in-answer'),
        steps: [
          ['read', 'internal/oauth/devicecode_test.go'],
          ['edit', 'internal/oauth/devicecode.go', 'time.Sleep(interval)', 'wait(ctx, interval)'],
          ['edit', 'internal/oauth/devicecode_test.go', 'time.Sleep', 'waits(t)'],
          ['run', 'go test -count=20 ./internal/oauth', 'Run the tests of the sign-in 20 times'],
          ['edit', 'docs/usage.md', '| `agentlog start', '| `agentlog login` | Signs you in. |'], TESTS, PASSED,
        ],
        phases: [['Take the waiting out of the tests', 'The tests record how long the program would wait. All of them take 40 milliseconds.']],
      },
      {
        kind: 'test', minutes: 6, cost: 0.31, pause: 9, answer: text('sign-in-test'),
        steps: [['run', 'go vet ./...', 'Look for mistakes that the compiler accepts'], ['run', 'go test -v ./internal/oauth', 'Run the tests of the sign-in'], ['search', 'Fprint', 'internal/cli'], ['run', 'go run . login', 'Sign in by hand at a server that refuses']],
        phases: [['Check the requirements', 'Ran the tests and signed in by hand at a server that refuses. All requirements hold.']],
      },
    ],
  },
  {
    id: TASK.csv, title: 'Export the week as CSV', status: 'waiting', pull: 42, at: minutesAgo(150), prompt: 'Add `agentlog export`, which prints the hours of this week as CSV: one line for each day and project.\n\nThe hours must be the ones that `agentlog week` prints.',
    criteria: '- Names with commas and quotes stay as they are.\n- The hours equal those of `agentlog week`.', tags: ['reports', 'priority:high'], fields: { spec_source_path: 'specs/reports/csv-export.md', budget: { minutes: 45, cost_usd: 5 } },
    files: { 'the week by hand.csv': 'day,project,hours\n2026-03-02,website,3.25\n2026-03-02,"app, iPhone",4.50\n2026-03-03,website,6.00\n' },
    evidence: [
      { given: 1, says: 'Names with commas and quotes stay as they are.', by: 'test', run: 'go test -run TestCSV ./internal/report', before: '--- FAIL: TestCSVNames (0.00s)\n    csv_test.go:31: got 4 fields, want 3\nFAIL', after: 'ok  \tagentlog/internal/report\t0.031s' },
      { given: 2, says: 'The hours equal those of `agentlog week`.', by: 'output', run: 'go run . export', after: 'day,project,hours\n2026-03-02,website,3.25\n2026-03-02,"app, iPhone",4.50\n2026-03-03,website,6.00' },
      { says: 'A spreadsheet opens the file with its columns apart.', by: 'none', why: 'No spreadsheet is installed here.' },
    ],
    hooks: [
      { name: 'go vet ./...', outcome: 'passed', prints: '' },
      { name: 'make test', outcome: 'passed', prints: 'go test ./...\nok  \tagentlog/internal/api\t0.214s\nok  \tagentlog/internal/cli\t0.088s\nok  \tagentlog/internal/report\t0.031s\n' },
      { name: 'Every command is documented', outcome: 'failed', answers: '`agentlog export` is in the help of the program, but not in [docs/commands.md](docs/commands.md), which lists all the others.\n\nFAIL' },
    ],
    turns: [
      {
        minutes: 21, cost: 1.12, pause: 5, answer: text('csv-answer'),
        steps: [
          ['read', 'specs/reports/csv-export.md'], ['read', 'internal/report/week.go'],
          ['say', 'The sum of a week can be split into days if it takes the end of the time as well.'],
          ['edit', 'internal/report/week.go', 'from := WeekStart(now)', 'return between(all, WeekStart(now), now, now)'],
          ['write', 'internal/report/csv.go', 'package report'], ['write', 'internal/report/csv_test.go', 'package report'], ['write', 'internal/cli/export.go', 'package cli'],
          ['run', 'go test ./internal/report', 'Run the tests of the report'], TESTS, PASSED,
        ],
        phases: [
          ['Split the week into days', 'The sum of a week now works for any time, so that a day and a week cannot disagree.'],
          ['Write the CSV', 'Added agentlog export with one line for each day and project.'],
        ],
      },
    ],
    review: {
      method: 'consensus', minutes: 4, outcome: 'failed', problems: 3,
      votes: [
        {
          model: MODEL.claude, outcome: 'failed', cost: 0.31,
          requirements: [
            { says: 'Names with commas and quotes stay as they are.', met: true },
            { says: 'The hours equal those of `agentlog week`.', met: false, why: 'An entry that is still running counts in `agentlog week` and is missing here.' },
          ],
          faults: [FORMULA],
        },
        { model: MODEL.codex, outcome: 'failed', cost: 0.22, faults: [FORMULA, { file: 'internal/cli/export.go', line: 14, says: 'An error of the disk is not shown, so half a file looks like all of it.' }] },
        { model: 'claude-sonnet-4-5', outcome: 'passed', cost: 0.09 },
      ],
    },
  },
  {
    id: TASK.running, title: 'Show what is running on the page', status: 'waiting', at: minutesAgo(88), workflow: 'careful-change', prompt: 'The page of the week should say which project an agent is working on, and for how long. Show nothing while none is at work.',
    tags: ['web', 'priority:medium'], fields: { spec_source_path: 'specs/web/running-entry.md' },
    evidence: [
      { says: 'The page says which project an agent is working on, and for how long.', by: 'picture', file: 'running.png' },
      { says: 'Nothing is shown while nothing is running.', by: 'output', run: 'curl -i localhost:7171/api/running', after: 'HTTP/1.1 204 No Content', old: true },
    ],
    turns: [
      {
        agent: ['planner', 'Planner', 'done'], minutes: 5, cost: 0.21, answer: '1. `internal/api/server.go`: `GET /api/running` answers with the entry, or with 204 when there is none.\n2. `web/index.html`: a line above the table, hidden at first.\n3. `web/app.js`: ask once a minute and fill in the line.\n\nIt is done when the line goes away after `agentlog stop`.',
        steps: [['read', 'web/app.js'], ['read', 'internal/api/server.go'], ['read', 'internal/entries/store.go']],
        phases: [['Plan the change', 'The planner wrote down three steps: an address of the API, a line on the page, and a request once a minute.']],
      },
      {
        agent: ['impl', 'Implementation', 'done'], minutes: 13, cost: 0.93, answer: 'The page says what is running, for example “website, for 1 h 20 min”. It asks once a minute.',
        steps: [
          ['edit', 'internal/api/server.go', 'mux.HandleFunc("POST', 'mux.HandleFunc("GET /api/running"'], ['edit', 'web/index.html', '<h1>', '<p id="running" hidden></p>'],
          ['edit', 'web/app.js', 'showWeek();', 'showRunning();'], ['edit', 'web/style.css', 'td:last-child', '#running'], TESTS, PASSED,
        ],
        phases: [['Follow the plan', 'Added the address of the API and the line on the page.']],
      },
      {
        agent: ['tester', 'Tester', 'passed'], minutes: 6, cost: 0.19, answer: 'The line comes when an entry starts and goes away after `agentlog stop`.\n\n**PASS**',
        steps: [['run', 'go run . serve', 'Serve the page'], ['run', 'curl -i localhost:7171/api/running', 'Ask what is running'], TESTS, PASSED],
        phases: [['Try it in both states', 'With a running entry the page shows it. Without one the API answers with 204 and the line is hidden.']],
      },
      {
        agent: ['second-reader', 'Second reader', 'done'], beside: true, minutes: 4, cost: 0.12, pause: 4, answer: 'The page says what is running and for how long, and the line goes away after `agentlog stop`. I understood the change without the task.\n\nOne thing to look at: a long name of a project takes two lines on a phone.',
        steps: [['run', 'git diff', 'Read the changes'], ['read', 'web/app.js'], ['read', 'web/style.css']],
        phases: [['Read the changes', 'The second reader understood the change without the task and found that a long name takes two lines on a phone.']],
      },
    ],
    review: {
      method: 'debate', minutes: 6, outcome: 'failed', problems: 2,
      votes: [{
        model: MODEL.codex, outcome: 'failed', cost: 0.55,
        faults: [
          { file: 'web/app.js', line: 27, says: 'The page goes on saying that a project is running after the server was stopped.', state: 'agreed', answer: 'Right, a request that fails must hide the line.' },
          { file: 'web/app.js', line: 31, says: 'The page asks once a minute, so the line can be a minute late.', state: 'disputed', answer: 'The spec asks for once a minute.' },
          { file: 'internal/api/server.go', line: 58, says: 'The API answers with 204 where the others answer with an empty list.', state: 'withdrawn', answer: 'There is one entry at most, so it is no list.' },
        ],
      }],
    },
  },
  {
    // demo.sh writes to it, so that it works while somebody looks.
    id: TASK.signOut, title: 'Sign out and forget the token', status: 'waiting', pull: 41, at: minutesAgo(34), prompt: 'Add `agentlog logout`. It removes the token from this computer.\n\nSigning out twice is no error.',
    tags: ['cli', 'priority:medium'], fields: { spec_source_path: 'specs/api/sign-out.md' },
    turns: [{
      minutes: 11, cost: 0.58, pause: 20, answer: '`agentlog logout` removes `~/.agentlog/token.json`. A second time it does nothing and says the same.\n\nThe identity server still accepts the old token until it expires. Shall I also tell it that the token is no longer used?',
      steps: [['read', 'specs/api/sign-out.md'], ['read', 'internal/cli/auth.go'], ['edit', 'internal/cli/auth.go', 'func login(', 'func logout('], ['write', 'internal/cli/auth_test.go', 'package cli'], ['run', 'go test ./internal/cli', 'Run the tests of the command line'], TESTS, PASSED],
      phases: [['Remove the token', 'agentlog logout removes the file. Doing it twice is no error.']],
    }],
  },
  {
    id: TASK.tags, title: 'Add up the hours by tag', status: 'failed', at: minutesAgo(76), prompt: 'Words that begin with # in the note of an entry are tags. Add `agentlog week --by tag`, which adds up the hours by tag instead of by project.',
    tags: ['reports', 'priority:low'],
    turns: [{
      minutes: 9, cost: 0.37, answer: 'API Error: the model is overloaded. Please try again later.',
      steps: [['read', 'internal/report/week.go'], ['write', 'internal/report/tags.go', 'package report'], ['say', 'The sum by tag is there. Next is the option of the command.'], ['read', 'internal/cli/week.go']],
      phases: [['Add up by tag', 'The sum by tag is written. The agent stopped before it came to the command.']],
    }],
    failure: { category: 'agent_error', text: 'API Error: the model is overloaded. Please try again later.' },
  },
  {
    id: TASK.links, title: 'Check the links of the docs', status: 'done', pull: 37, at: minutesAgo(290), routine: ROUTINE.links, prompt: 'Open every link in README.md, docs/ and specs/. Correct those that lead nowhere.', tags: ['docs', `spawned-by:${ROUTINE.links}`],
    turns: [{
      minutes: 3, cost: 0.09, pause: 30, answer: 'One of the 32 links led nowhere: `README.md` had an earlier name of the spec of the sign-in. It is corrected.',
      steps: [['search', '\\]\\(', 'docs'], ['run', 'sh -c "for f in $(rg -l \'\\]\\(\' docs specs); do echo $f; done"', 'List the files that have links'], ['edit', 'README.md', 'specs/api/sign-in.md', 'specs/api/device-sign-in.md']],
      phases: [['Follow every link', 'Checked 32 links in 18 files and corrected one of them.']],
    }],
  },
  {
    id: TASK.restore, title: 'Say how to go back to an earlier copy', status: 'done', harness: 'codex', prompt: 'agentlog keeps ten copies of the file of the entries. Write a page in docs/ that says how to go back to one of them.', tags: ['docs'],
    turns: [{
      minutes: 7, cost: 0.29, pause: 16, answer: 'Added `docs/backup.md` with four steps. I followed them once with a file of my own.',
      steps: [['read', 'internal/entries/backup.go'], ['run', 'go run . list', 'Look at the entries'], ['write', 'docs/backup.md', '# Going back to an earlier copy']],
      phases: [['Try it and write it down', 'Went back to an earlier copy once and wrote down the four steps.']],
    }],
  },
];

const BACKLOG = [
  { id: TASK.signInPage, title: 'Sign in on the page', status: 'backlog', position: 0, at: minutesAgo(52), prompt: 'Add a button to the page that starts the same sign-in as `agentlog login` and shows the code. Once somebody is signed in, it shows their name and a button to sign out.', tags: ['web', 'priority:high'], fields: { depends_on: [TASK.signIn, TASK.signOut] } },
  { id: TASK.month, title: 'Report of the month', status: 'backlog', position: 1, at: minutesAgo(47), prompt: 'Add `agentlog month`. It adds up a month as `agentlog week` does for a week, and takes an earlier month as `2026-02`.', tags: ['reports', 'priority:medium'], fields: { scheduled_at: day(-1, '09:00') } },
  { id: TASK.importing, title: 'Read entries from a CSV file', status: 'backlog', position: 2, harness: 'codex', at: minutesAgo(45), prompt: 'Add `agentlog import <file>`. It reads entries that another program has exported, and says how many lines it could not read.', tags: ['cli', 'priority:low'] },
];

// The work of the weeks before. `key` is that of its commit in workspace.mjs.
const old = (n, key, title, tags, harness, prompt, answer, turns) => ({
  id: `e000000${n}-0000-4000-8000-00000000000${n}`, key, title, tags, harness, prompt, status: 'done', archived: true,
  turns: turns.map(([minutes, cost, pause, reply, phase], i) => ({ minutes, cost, pause, reply, answer: i === turns.length - 1 ? answer : 'A first version is there. Please look at it.', steps: [['search', 'func ', 'internal'], TESTS, PASSED], phases: [[title, phase]] })),
});
const EARLIER = [
  old(1, 'week', 'Add up the hours of a week', ['reports'], 'claude', 'Add `agentlog week`. It adds up how long agents worked this week, by project.', '`agentlog week` prints the hours by project, the largest first.', [[18, 0.94, 12, undefined, 'Added internal/report with the sum of a week.'], [7, 0.38, 25, 'Weeks begin on Monday here.', 'A week begins on Monday now.']]),
  old(2, 'restart', 'Keep an entry running over a restart', ['bug'], 'claude', 'After a restart `agentlog stop` says that nothing is running. The agent should still be able to end its entry.', '`Open` looks at the last entry now, so `agentlog stop` finds it.', [[9, 0.52, 11, undefined, 'The store forgot what was running when it was opened again.']]),
  old(3, 'api', 'Serve the entries over HTTP', ['api'], 'claude', 'Add `agentlog serve` with the hours of this week and a way to start an entry.', 'Two addresses are there: `GET /api/week` and `POST /api/entries`.', [[24, 1.63, 18, undefined, 'Added internal/api with two addresses.'], [11, 0.71, 40, 'Answer with JSON when a request is refused, too.', 'Refusals are JSON now.']]),
  old(4, 'limit', 'Limit the size of a request', ['api', 'security'], 'codex', 'A request to the API can be as large as it likes. Refuse what is larger than 64 kB.', 'Larger requests are refused with status 400.', [[8, 0.33, 9, undefined, 'The body of a request is read up to 64 kB.']]),
  old(5, 'page', 'A page with the hours of this week', ['web'], 'claude', 'Add a small page that `agentlog serve` shows at `/`. No framework and no build step.', 'The page is three files that are built into the program.', [[21, 1.38, 30, undefined, 'Added web/ and served it.'], [6, 0.29, 14, 'Put the hours to the right.', 'The hours are at the right edge.']]),
  old(6, 'backup', 'Keep copies of the file', ['core'], 'claude', 'Copy the file of the entries before each change and keep the last ten copies.', 'Ten copies are kept beside the file. The oldest goes first.', [[16, 0.87, 22, undefined, 'Added internal/entries/backup.go.']]),
  old(7, 'client', 'A client of the identity server', ['cli', 'security'], 'claude', 'Add a package that can ask an identity server for a token and save it for its owner only.', 'The package is there, and the token file can be read by its owner only.', [[19, 1.21, 26, undefined, 'Added internal/oauth.'], [5, 0.24, 8, 'Test the mode of the file.', 'A test reads the mode of the file.']]),
  old(8, 'rounding', 'Round the hours to a quarter', ['reports'], 'codex', 'Finance counts in quarters of an hour. Round the sum of each project.', 'Sums are rounded to 15 minutes.', [[6, 0.27, 7, undefined, 'The sum of each project is rounded.']]),
];

const DELETED = [
  { id: 'f0000001-0000-4000-8000-000000000001', title: 'Colors in the list of entries', status: 'backlog', at: day(4, '10:15'), prompt: 'Print each project of `agentlog list` in a color of its own.', tags: ['cli'], deleted: { deleted_at: day(1, '09:20') } },
  {
    id: 'f0000002-0000-4000-8000-000000000002', title: 'Try SQLite for the entries', status: 'waiting', at: day(5, '14:05'), prompt: 'Keep the entries in SQLite and measure whether it is faster.', tags: ['core'],
    turns: [{ minutes: 12, cost: 0.66, answer: 'SQLite needs 5 ms and the file 2 ms with ten thousand entries. I would keep the file.', steps: [TESTS, PASSED], phases: [['Measure both', 'The file is faster with ten thousand entries.']] }],
    deleted: { deleted_at: day(3, '16:45') },
  },
];

/** Runs at a time of day, on some days of the week. */
const routine = (id, title, prompt, tags, position, at, days, fired, enabled = true) => ({
  id, title, prompt, tags, position, status: 'backlog', at: day(18, '09:10'),
  fields: {
    kind: 'routine', routine_enabled: enabled, routine_spawn_flow: 'implement', routine_last_fired_at: fired, routine_set_at: day(18, '09:10'),
    routine_daily: { at, days, zone: new Intl.DateTimeFormat().resolvedOptions().timeZone },
  },
});
const ROUTINES = [
  routine(ROUTINE.links, 'Check the links of the docs', 'Open every link in README.md, docs/ and specs/. Correct those that lead nowhere.', ['docs'], 3, '10:10', [], minutesAgo(290)),
  routine(ROUTINE.updates, 'Look for a newer Go', 'Look whether a newer version of Go is out. If there is one, change go.mod and run all tests with it.', ['chore'], 4, '08:00', [1], day(3, '08:00')),
  routine(ROUTINE.tidy, 'Look for code that nothing uses', 'Look for functions and files that nothing uses any more, and remove them one commit at a time.', ['chore'], 5, '08:00', [5], day(12, '08:00'), false),
];

/** When a task was made that ended at this time. */
const before = (end, turns) => later(end, -60 * (2 + turns.reduce((sum, t) => sum + t.minutes + (t.pause ?? 2), 0)));

/** All stories. Those whose commit has a time end at it. */
export function stories(commits) {
  const commitOf = (s) => commits.find((c) => c.key === (s.key ?? s.id));
  return [...TODAY, ...BACKLOG, ...ROUTINES, ...EARLIER, ...DELETED].map((s) => ({ ...s, at: s.at ?? before(commitOf(s).at, s.turns), commit: commitOf(s) }));
}
