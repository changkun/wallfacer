// The question about an entry that nobody stopped, the answer with a task in it, and what the agent
// of that task does, also with a comment on one of its lines. All of it is in the language of the page, but for the code.
import type { Work } from '../agent';
import { added, changed } from '../diff';
import { said } from '../film/words';

export const QUESTION = said('I forget to stop the timer in the evening. What could tally do about it?', '我晚上经常忘记停止计时，tally 能做些什么？');
export const TITLE = said('Warn when an entry runs for a long time', '计时过久时提醒');

const REMINDER = '`website has been running for 14 h. Stop it with "tally stop --at 18:00".`';
const PROPOSAL = said(`Print one line after every command while an entry has been running for more than ten hours:

${REMINDER}

Add \`tally stop --at <time>\`, which ends the entry at an earlier time of the day. A time before its start is refused with one sentence.`,
`一条记录持续超过 10 小时后，每次执行命令都输出一行提醒：

${REMINDER}

新增 \`tally stop --at <time>\`，把结束时间设为当天较早的时刻。如果早于开始时间，就用一句话说明原因并拒绝。`);

const ANSWER = said(`Today \`tally\` says nothing about an entry that is still running. It ends only with \`tally stop\` or with the next \`tally start\`, so a forgotten one counts the whole night.

I would not stop it automatically: \`tally\` cannot know when you went home. A reminder, and a way to say the right time afterwards, are enough.

\`\`\`task ${TITLE}
${PROPOSAL}
\`\`\`

It is a small change in \`internal/cli\`, and the file of the entries stays as it is.`,
`现在 \`tally\` 不会提示还在进行的记录。只有执行 \`tally stop\` 或下一次 \`tally start\` 时，记录才会结束，所以忘记停止时，整个晚上都会算进去。

我不建议自动停止，因为 \`tally\` 不知道你什么时候下班。提醒你，并允许事后填写正确的时间，就够了。

\`\`\`task ${TITLE}
${PROPOSAL}
\`\`\`

这只是 \`internal/cli\` 中的小改动，记录文件的格式不变。`);

export const answer: Work = {
  steps: [
    { say: said('I look at how an entry ends today.', '我先看看现在一条记录怎样结束。') },
    { read: 'internal/entries/store.go' },
    { search: 'store.Stop', in: 'internal' },
    { run: 'go run . list', about: said('Print the entries', '列出记录'), gives: '2026-03-02 09:10  website        14h20m  new front page\n2026-03-03 08:55  Rail, north     3h5m  timetable' },
  ],
  answer: ANSWER,
  seconds: 8,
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

/** The change of the task, with the file that says it. */
const changesWith = (remind: string) => [
  changed('docs/usage.md', 6, '\n | `tally start <project> [note]` | Starts an entry. A running one is stopped first. |\n-| `tally stop` | Stops the running entry. |\n+| `tally stop [--at <time>]` | Stops the running entry, now or at an earlier time. |\n | `tally week` | Prints the hours of this week by project. |\n'),
  changed('internal/cli/cli.go', 47, '\n \tif err := run(args[1:], out); err != nil {\n \t\tfmt.Fprintln(errs, "tally:", err)\n \t\treturn 1\n \t}\n+\tif store, err := open(); err == nil {\n+\t\tremind(store, time.Now(), errs)\n+\t}\n \treturn 0\n }\n'),
  added('internal/cli/remind.go', remind),
].join('');

const remind: Work = {
  steps: [
    { read: 'internal/cli/cli.go' }, { read: 'internal/entries/store.go' },
    { think: said('The reminder belongs after every command, so Run is the place for it. The time for --at is one of today, or of yesterday when it lies ahead.', '每个命令之后都要提醒，所以应该放在 Run 里。--at 的时间是今天的；如果还没到，就是昨天的。') },
    { say: said('I begin with the reminder. It goes to the error output, so that `tally week` can still be read by another program.', '先做提醒。它输出到标准错误，这样其他程序仍然可以读取 `tally week` 的结果。') },
    { write: 'internal/cli/remind.go', text: REMIND },
    { edit: 'internal/cli/cli.go', from: 'func stop(_ []string, out io.Writer) error {', to: 'func stop(args []string, out io.Writer) error {' },
    { run: 'go test ./internal/cli', about: said('Run the tests of the commands', '运行命令的测试'), gives: '--- FAIL: TestStopAt (0.00s)\n    stop_test.go:27: 18:00 is before the start, want an error\nFAIL', fails: true },
    { edit: 'internal/cli/cli.go', from: 'store.Stop(at)', to: 'if at.Before(last.Start) {' },
    { run: 'make test', about: said('Run all tests', '运行全部测试'), gives: 'go vet ./...\ngo test ./...\nok  \ttally/internal/cli\t0.097s\nok  \ttally/internal/entries\t0.041s\nok  \ttally/internal/report\t0.030s' },
  ],
  answer: said('After every command `tally` now says when an entry has been running for more than ten hours.\n\n`tally stop --at 18:00` ends it at that time. When 18:00 is still to come, the one of yesterday is meant, and a time before the start is refused.\n\nThe reminder goes to the error output, so the output of `tally week` stays the same for other programs.',
    '现在每次执行命令后，如果有记录持续超过 10 小时，`tally` 都会提醒。\n\n`tally stop --at 18:00` 把记录的结束时间设为 18:00。如果今天还没到 18:00，就是指昨天；早于开始时间会被拒绝。\n\n提醒输出到标准错误，所以其他程序读取的 `tally week` 结果不变。'),
  commit: 'cli: warn when an entry runs for a long time',
  diff: () => changesWith(REMIND),
  evidence: [
    { says: said('A line is printed while an entry has been running for more than ten hours.', '记录持续超过 10 小时后，会输出一行提醒。'), by: 'output', run: 'go run . list', after: 'website has been running for 14 h. Stop it with "tally stop --at 18:00".' },
    { says: said('A time before the start is refused.', '早于开始时间的时刻会被拒绝。'), by: 'test', run: 'go test -run TestStopAt ./internal/cli', before: '--- FAIL: TestStopAt (0.00s)\nFAIL', after: 'ok  \ttally/internal/cli\t0.097s' },
  ],
};

/** What a person says to one line of it, and what the agent makes of that. */
export const COMMENT = said('Not everyone works ten hours. Read the limit from TALLY_LONG, with ten hours as the default.', '每个人的工作时间不同。请从 TALLY_LONG 读取这个上限，默认仍为 10 小时。');
export const LINE = 'const tooLong = 10 * time.Hour';

const FROM_SETTING = `// tooLong is how long an entry may run until it counts as forgotten: TALLY_LONG, or ten hours.
func tooLong() time.Duration {
	if limit, err := time.ParseDuration(os.Getenv("TALLY_LONG")); err == nil && limit > 0 {
		return limit
	}
	return 10 * time.Hour
}`;

const withSetting: Work = {
  steps: [
    { read: 'internal/cli/remind.go' },
    { say: said('The limit becomes a setting. `time.ParseDuration` reads values such as `9h30m`.', '把上限改为可以设置的值。`time.ParseDuration` 可以读取 `9h30m` 这样的时长。') },
    { edit: 'internal/cli/remind.go', from: LINE, to: 'func tooLong() time.Duration {' },
    { run: 'make test', about: said('Run all tests', '运行全部测试'), gives: 'go vet ./...\ngo test ./...\nok  \ttally/internal/cli\t0.101s\nok  \ttally/internal/entries\t0.040s\nok  \ttally/internal/report\t0.031s' },
  ],
  answer: said('The limit is now read from `TALLY_LONG`, as in `TALLY_LONG=9h30m tally list`. Without it, ten hours count as too long.', '现在从 `TALLY_LONG` 读取上限，例如 `TALLY_LONG=9h30m tally list`。没有设置时，仍以 10 小时为准。'),
  replies: { [COMMENT]: said('Changed. `TALLY_LONG` takes a duration such as `9h30m`.', '已修改。`TALLY_LONG` 可以是 `9h30m` 这样的时长。') },
  commit: remind.commit,
  diff: () => changesWith(REMIND.replace('"io"\n', '"io"\n\t"os"\n').replace(`// tooLong is more than a day of work.\n${LINE}`, FROM_SETTING).replace('< tooLong {', '< tooLong() {')),
  evidence: remind.evidence,
  seconds: 7,
};

/** The work for the proposed task, or undefined for any other. */
export const workFor = (title: string | undefined): Work | undefined => (title === TITLE ? remind : undefined);
/** What its agent does with a message, or undefined for any other. */
export const reworkFor = (title: string | undefined, message: string): Work | undefined => (title === TITLE && message.includes(COMMENT) ? withSetting : undefined);
