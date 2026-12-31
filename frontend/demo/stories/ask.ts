// The question about an agent that worked all night, the answer with a task in it, and what the agent
// of that task does, also with a comment on one of its lines. All of it is in the language of the page, but for the code.
import type { Work } from '../agent';
import { added, changed } from '../diff';
import { said } from '../film/words';

export const QUESTION = said('An agent worked all night and nobody noticed. What could agentlog do about that?', '昨晚有个 agent 跑了一整夜都没人发现，agentlog 能做些什么？');
export const TITLE = said('Warn when an agent runs for a long time', 'Agent 运行过久时提醒');

const REMINDER = '`An agent has worked on website for 14 h. If it is done, run "agentlog stop --at 18:00".`';
const PROPOSAL = said(`Print one line after every command while an entry has been running for more than four hours:

${REMINDER}

Add \`agentlog stop --at <time>\`, which ends the entry at an earlier time. A time before its start is refused with one sentence.`,
`一条记录持续超过 4 小时后，每次执行命令都输出一行提醒：

${REMINDER}

新增 \`agentlog stop --at <time>\`，把结束时间设为较早的时刻。如果早于开始时间，就用一句话说明原因并拒绝。`);

const ANSWER = said(`Today \`agentlog\` says nothing about an entry that is still running. It ends only with \`agentlog stop\` or with the next \`agentlog start\`, so an agent that is stuck, or that broke off without \`agentlog stop\`, counts the whole night.

I would not end the entry automatically: \`agentlog\` cannot know whether the agent is still doing something useful. A reminder after every command, and a way to enter the right time afterwards, are enough.

\`\`\`task ${TITLE}
${PROPOSAL}
\`\`\`

It is a small change in \`internal/cli\`, and the file of the entries stays as it is.`,
`现在 \`agentlog\` 不会提示还在进行的记录。只有执行 \`agentlog stop\` 或下一次 \`agentlog start\` 时，记录才会结束。如果 agent 卡住了，或者没有执行 \`agentlog stop\` 就中断了，整个晚上都会算进去。

我不建议自动结束记录，因为 \`agentlog\` 无法判断 agent 是否还在做有用的事。每次执行命令后提醒一次，并允许事后填写正确的结束时间，就够了。

\`\`\`task ${TITLE}
${PROPOSAL}
\`\`\`

这只是 \`internal/cli\` 中的小改动，记录文件的格式不变。`);

export const answer: Work = {
  steps: [
    { say: said('I look at how an entry ends today.', '我先看看现在一条记录怎样结束。') },
    { read: 'internal/entries/store.go' },
    { search: 'store.Stop', in: 'internal' },
    { run: 'go run . list', about: said('Print the entries', '列出记录'), gives: '2026-03-02 13:55  app, iPhone    3h5m0s  start screen\n2026-03-02 17:40  website      14h20m0s  new front page' },
  ],
  answer: ANSWER,
  seconds: 8,
};

const REMIND = `package cli

import (
	"fmt"
	"io"
	"time"

	"example.com/agentlog/internal/entries"
)

// tooLong is longer than most runs of an agent take.
const tooLong = 4 * time.Hour

// remind says that an agent has been at work for so long that somebody should look.
func remind(store *entries.Store, now time.Time, out io.Writer) {
	all := store.All()
	if len(all) == 0 {
		return
	}
	last := all[len(all)-1]
	if !last.Running() || last.Length(now) < tooLong {
		return
	}
	fmt.Fprintf(out, "An agent has worked on %s for %d h. If it is done, run \\"agentlog stop --at 18:00\\".\\n", last.Project, int(last.Length(now).Hours()))
}
`;

/** The change of the task, with the file that says it. */
const changesWith = (remind: string) => [
  changed('docs/usage.md', 6, '\n | `agentlog start <project> [note]` | Starts an entry. A running one is stopped first. |\n-| `agentlog stop` | Stops the running entry. |\n+| `agentlog stop [--at <time>]` | Stops the running entry, now or at an earlier time. |\n | `agentlog week` | Prints the hours of this week by project. |\n'),
  changed('internal/cli/cli.go', 47, '\n \tif err := run(args[1:], out); err != nil {\n \t\tfmt.Fprintln(errs, "agentlog:", err)\n \t\treturn 1\n \t}\n+\tif store, err := open(); err == nil {\n+\t\tremind(store, time.Now(), errs)\n+\t}\n \treturn 0\n }\n'),
  added('internal/cli/remind.go', remind),
].join('');

const remind: Work = {
  steps: [
    { read: 'internal/cli/cli.go' }, { read: 'internal/entries/store.go' },
    { think: said('The reminder belongs after every command, so Run is the place for it. The time for --at is one of today, or of yesterday when it lies ahead.', '每个命令之后都要提醒，所以应该放在 Run 里。--at 的时间是今天的；如果还没到，就是昨天的。') },
    { say: said('I begin with the reminder. It goes to the error output, so that `agentlog week` can still be read by another program.', '先做提醒。它输出到标准错误，这样其他程序仍然可以读取 `agentlog week` 的结果。') },
    { write: 'internal/cli/remind.go', text: REMIND },
    { edit: 'internal/cli/cli.go', from: 'func stop(_ []string, out io.Writer) error {', to: 'func stop(args []string, out io.Writer) error {' },
    { run: 'go test ./internal/cli', about: said('Run the tests of the commands', '运行命令的测试'), gives: '--- FAIL: TestStopAt (0.00s)\n    stop_test.go:27: 18:00 is before the start, want an error\nFAIL', fails: true },
    { edit: 'internal/cli/cli.go', from: 'store.Stop(at)', to: 'if at.Before(last.Start) {' },
    { run: 'make test', about: said('Run all tests', '运行全部测试'), gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/cli\t0.097s\nok  \tagentlog/internal/entries\t0.041s\nok  \tagentlog/internal/report\t0.030s' },
  ],
  answer: said('After every command `agentlog` now says when an entry has been running for more than four hours.\n\n`agentlog stop --at 18:00` ends it at that time. When 18:00 is still to come, the one of yesterday is meant, and a time before the start is refused.\n\nThe reminder goes to the error output, so the output of `agentlog week` stays the same for other programs.',
    '现在每次执行命令后，如果有记录持续超过 4 小时，`agentlog` 都会提醒。\n\n`agentlog stop --at 18:00` 把记录的结束时间设为 18:00。如果今天还没到 18:00，就是指昨天；早于开始时间会被拒绝。\n\n提醒输出到标准错误，所以其他程序读取的 `agentlog week` 结果不变。'),
  commit: 'cli: warn when an agent runs for a long time',
  diff: () => changesWith(REMIND),
  evidence: [
    { says: said('A line is printed while an entry has been running for more than four hours.', '记录持续超过 4 小时后，会输出一行提醒。'), by: 'output', run: 'go run . list', after: 'An agent has worked on website for 14 h. If it is done, run "agentlog stop --at 18:00".' },
    { says: said('A time before the start is refused.', '早于开始时间的时刻会被拒绝。'), by: 'test', run: 'go test -run TestStopAt ./internal/cli', before: '--- FAIL: TestStopAt (0.00s)\nFAIL', after: 'ok  \tagentlog/internal/cli\t0.097s' },
  ],
};

/** What a person says to one line of it, and what the agent makes of that. */
export const COMMENT = said('Some runs take longer. Read the limit from AGENTLOG_LONG, with four hours as the default.', '有些任务本来就要跑更久。请从 AGENTLOG_LONG 读取这个上限，默认仍为 4 小时。');
export const LINE = 'const tooLong = 4 * time.Hour';

const FROM_SETTING = `// tooLong is how long an agent may work until somebody is reminded: AGENTLOG_LONG, or four hours.
func tooLong() time.Duration {
	if limit, err := time.ParseDuration(os.Getenv("AGENTLOG_LONG")); err == nil && limit > 0 {
		return limit
	}
	return 4 * time.Hour
}`;

const withSetting: Work = {
  steps: [
    { read: 'internal/cli/remind.go' },
    { say: said('The limit becomes a setting. `time.ParseDuration` reads values such as `90m`.', '把上限改为可以设置的值。`time.ParseDuration` 可以读取 `90m` 这样的时长。') },
    { edit: 'internal/cli/remind.go', from: LINE, to: 'func tooLong() time.Duration {' },
    { run: 'make test', about: said('Run all tests', '运行全部测试'), gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/cli\t0.101s\nok  \tagentlog/internal/entries\t0.040s\nok  \tagentlog/internal/report\t0.031s' },
  ],
  answer: said('The limit is now read from `AGENTLOG_LONG`, as in `AGENTLOG_LONG=8h agentlog list`. Without it, four hours count as too long.', '现在从 `AGENTLOG_LONG` 读取上限，例如 `AGENTLOG_LONG=8h agentlog list`。没有设置时，仍以 4 小时为准。'),
  replies: { [COMMENT]: said('Changed. `AGENTLOG_LONG` takes a duration such as `90m`.', '已修改。`AGENTLOG_LONG` 可以是 `90m` 这样的时长。') },
  commit: remind.commit,
  diff: () => changesWith(REMIND.replace('"io"\n', '"io"\n\t"os"\n').replace(`// tooLong is longer than most runs of an agent take.\n${LINE}`, FROM_SETTING).replace('< tooLong {', '< tooLong() {')),
  evidence: remind.evidence,
  seconds: 7,
};

/** The work for the proposed task, or undefined for any other. */
export const workFor = (title: string | undefined): Work | undefined => (title === TITLE ? remind : undefined);
/** What its agent does with a message, or undefined for any other. */
export const reworkFor = (title: string | undefined, message: string): Work | undefined => (title === TITLE && message.includes(COMMENT) ? withSetting : undefined);
