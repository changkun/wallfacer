// The question that is already written in a new chat, the answer with a task in it, and what the
// agent of that task does.
import type { Work } from '../agent';
import { added, changed } from '../diff';

export const QUESTION = 'I forget to stop the timer in the evening. What could tally do about it?';
const TITLE = 'Warn when an entry runs for a long time';

const PROPOSAL = `Print one line after every command while an entry has been running for more than ten hours:

\`website has been running for 14 h. Stop it with "tally stop --at 18:00".\`

Add \`tally stop --at <time>\`, which ends the entry at an earlier time of the day. A time before its start is refused with one sentence.`;

const ANSWER = `Today \`tally\` says nothing about an entry that is still running. It ends only with \`tally stop\` or with the next \`tally start\`, so a forgotten one counts the whole night.

I would not stop it automatically: \`tally\` cannot know when you went home. A reminder, and a way to say the right time afterwards, are enough.

\`\`\`task ${TITLE}
${PROPOSAL}
\`\`\`

It is a small change in \`internal/cli\`, and the file of the entries stays as it is.`;

export const answer: Work = {
  steps: [
    { say: 'I look at how an entry ends today.' },
    { read: 'internal/entries/store.go' },
    { search: 'store.Stop', in: 'internal' },
    { run: 'go run . list', about: 'Print the entries', gives: '2026-03-02 09:10  website        14h20m  new front page\n2026-03-03 08:55  Rail, north     3h5m  timetable' },
  ],
  answer: ANSWER,
  seconds: 10,
};

const REMIND = `package cli

import (
	"fmt"
	"io"
	"time"

	"example.com/tally/internal/entries"
)

// tooLong is more than a day of work.
const tooLong = 10 * time.Hour

// remind says that an entry has probably been forgotten.
func remind(store *entries.Store, now time.Time, out io.Writer) {
	all := store.All()
	if len(all) == 0 {
		return
	}
	last := all[len(all)-1]
	if !last.Running() || last.Length(now) < tooLong {
		return
	}
	fmt.Fprintf(out, "%s has been running for %d h. Stop it with \\"tally stop --at 18:00\\".\\n", last.Project, int(last.Length(now).Hours()))
}
`;

const remind: Work = {
  steps: [
    { read: 'internal/cli/cli.go' }, { read: 'internal/entries/store.go' },
    { think: 'The reminder belongs after every command, so Run is the place for it. The time for --at is one of today, or of yesterday when it lies ahead.' },
    { say: 'I begin with the reminder. It goes to the error output, so that `tally week` can still be read by another program.' },
    { write: 'internal/cli/remind.go', text: REMIND },
    { edit: 'internal/cli/cli.go', from: 'func stop(_ []string, out io.Writer) error {', to: 'func stop(args []string, out io.Writer) error {' },
    { run: 'go test ./internal/cli', about: 'Run the tests of the commands', gives: '--- FAIL: TestStopAt (0.00s)\n    stop_test.go:27: 18:00 is before the start, want an error\nFAIL', fails: true },
    { edit: 'internal/cli/cli.go', from: 'store.Stop(at)', to: 'if at.Before(last.Start) {' },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \ttally/internal/cli\t0.097s\nok  \ttally/internal/entries\t0.041s\nok  \ttally/internal/report\t0.030s' },
  ],
  answer: 'After every command `tally` now says when an entry has been running for more than ten hours.\n\n`tally stop --at 18:00` ends it at that time. When 18:00 is still to come, the one of yesterday is meant, and a time before the start is refused.\n\nThe reminder goes to the error output, so the output of `tally week` stays the same for other programs.',
  commit: 'cli: warn when an entry runs for a long time',
  diff: () => [
    changed('docs/usage.md', 6, '\n | `tally start <project> [note]` | Starts an entry. A running one is stopped first. |\n-| `tally stop` | Stops the running entry. |\n+| `tally stop [--at <time>]` | Stops the running entry, now or at an earlier time. |\n | `tally week` | Prints the hours of this week by project. |\n'),
    changed('internal/cli/cli.go', 47, '\n \tif err := run(args[1:], out); err != nil {\n \t\tfmt.Fprintln(errs, "tally:", err)\n \t\treturn 1\n \t}\n+\tif store, err := open(); err == nil {\n+\t\tremind(store, time.Now(), errs)\n+\t}\n \treturn 0\n }\n'),
    added('internal/cli/remind.go', REMIND),
  ].join(''),
  evidence: [
    { says: 'A line is printed while an entry has been running for more than ten hours.', by: 'output', run: 'go run . list', after: 'website has been running for 14 h. Stop it with "tally stop --at 18:00".' },
    { says: 'A time before the start is refused.', by: 'test', run: 'go test -run TestStopAt ./internal/cli', before: '--- FAIL: TestStopAt (0.00s)\nFAIL', after: 'ok  \ttally/internal/cli\t0.097s' },
  ],
};

/** The work for the proposed task, or undefined for any other. */
export const workFor = (title: string | undefined): Work | undefined => (title === TITLE ? remind : undefined);
