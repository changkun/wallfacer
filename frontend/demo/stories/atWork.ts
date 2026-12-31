// Two tasks that agents of other accounts work on while the demo is looked at, beside the one of the
// recording. They take longer than a film, so the board always has some work that runs.
import type { Work } from '../agent';
import { changed } from '../diff';
import { newTask } from '../routes/tasks';
import type { Board } from '../work';
import type { World } from '../world';

const SECONDS = 240;
const TESTS = 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/api\t0.198s\nok  \tagentlog/internal/cli\t0.101s\nok  \tagentlog/internal/entries\t0.043s\nok  \tagentlog/internal/report\t0.029s';

const undo: Work = {
  model: 'claude-opus-5.6', seconds: SECONDS,
  steps: [
    { read: 'internal/entries/store.go' }, { read: 'internal/cli/cli.go' }, { search: 'func (s *Store) Stop', in: 'internal' },
    { say: 'The end of the last entry is written once, so taking it back is safe as long as nothing was started since.' },
    { edit: 'internal/entries/store.go', from: 'func (s *Store) save() error {', to: 'func (s *Store) Reopen() (Entry, error) {' },
    { edit: 'internal/cli/cli.go', from: 'case "stop":', to: 'case "undo":' },
    { run: 'go test ./internal/entries', about: 'Run the tests of the entries', gives: 'ok  \tagentlog/internal/entries\t0.043s' },
    { edit: 'docs/usage.md', from: '| `agentlog stop` | Stops the running entry. |', to: '| `agentlog undo` |' },
    { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: '`agentlog undo` lets the entry go on that was stopped last. When another one was started since, it changes nothing and says so.',
  commit: 'cli: take back the last stop',
  diff: () => changed('docs/usage.md', 8, ' | `agentlog stop` | Stops the running entry. |\n+| `agentlog undo` | Lets the entry go on that was stopped last. |\n'),
  evidence: [{ says: 'The entry that was stopped last goes on.', by: 'test', run: 'go test -run TestReopen ./internal/entries', after: 'ok  \tagentlog/internal/entries\t0.041s' }],
};

const faster: Work = {
  model: 'gpt-6.3-astra', seconds: SECONDS,
  steps: [
    { read: 'internal/report/list.go' }, { run: 'go test -bench List ./internal/report', about: 'Measure the list', gives: 'BenchmarkList-10    \t      92\t  12841209 ns/op\nPASS' },
    { say: 'The file is read again for each day. Reading it once and sorting the entries by day is enough.' },
    { edit: 'internal/report/list.go', from: 'entries, err := store.On(day)', to: 'entries := byDay[day]' },
    { run: 'go test -bench List ./internal/report', about: 'Measure the list again', gives: 'BenchmarkList-10    \t    3180\t    371904 ns/op\nPASS' },
    { run: 'make test', about: 'Run all tests', gives: TESTS },
  ],
  answer: 'The list of a year takes 0.4 ms in place of 13 ms: the file is read once, and not again for each day.',
  commit: 'report: read the entries once for a list',
  diff: () => changed('internal/report/list.go', 21, ' \tfor _, day := range days {\n-\t\tentries, err := store.On(day)\n-\t\tif err != nil {\n-\t\t\treturn err\n-\t\t}\n+\t\tentries := byDay[day]\n \t\twriteDay(out, day, entries)\n'),
  evidence: [{ says: 'The list of a year takes less than 1 ms.', by: 'output', run: 'go test -bench List ./internal/report', after: 'BenchmarkList-10  3180  371904 ns/op' }],
};

const AT_WORK = [
  { title: 'Undo the last stop', prompt: 'Add `agentlog undo`, which lets the entry go on that was stopped last.', model_override: 'latere/anthropic/claude-opus-5.6', sandbox: 'topos', work: undo },
  { title: 'Faster list of entries', prompt: 'The list of a whole year is slow. Make it take less than 1 ms.', model_override: 'gpt-6.3-astra', sandbox: 'codex', work: faster },
] as const;

export const atWork = (title: string | undefined): Work | undefined => AT_WORK.find((it) => it.title === title)?.work;

export function beginWork(world: World, board: Board) {
  for (const { work: _work, ...task } of AT_WORK) {
    const made = newTask(task);
    world.add(made);
    board.start(made.id);
  }
}
