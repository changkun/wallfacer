// The chats of the workspace: one with an answer, one whose agent could not
// start, one whose answer has not come, and one that proposes tasks.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { CHAT } from '../ids.mjs';
import { day, later, minutesAgo } from './clock.mjs';
import { claudeOutput, usageOf } from './write-task.mjs';

const text = (name) => readFileSync(new URL(`./texts/${name}.md`, import.meta.url), 'utf8').trim();

const CHATS = [
  {
    id: CHAT.polling, name: 'How the sign-in waits', at: minutesAgo(24), spec: 'specs/api/device-sign-in.md',
    question: 'How does the sign-in wait for the token, and where is it tested?', answer: text('chat-polling'), cost: 0.21,
    steps: [
      ['say', 'I will read the code and its tests.'], ['read', 'internal/oauth/devicecode.go'], ['search', 'slow_down', 'internal/oauth'],
      ['run', 'go test ./internal/oauth', 'Run the tests of the sign-in'],
    ],
  },
  {
    id: CHAT.failed, name: 'Links in the docs', at: minutesAgo(64), question: 'Does every page of the docs have a link in the README?', answer: 'The agent could not start.',
    output: [{ type: 'result', is_error: true, code: 'agent_launch_failed', result: 'The agent could not start.', detail: 'opencode binary not resolved' }],
  },
  { id: CHAT.asked, name: 'Columns of the export', at: day(1, '11:20'), question: 'Which columns does the export need for an invoice?' },
  {
    id: CHAT.next, name: 'What to do next', at: day(2, '09:40'), question: 'What should be done next?', answer: text('chat-next'), cost: 0.17,
    steps: [['read', 'internal/report/status.go'], ['search', 'from.*to', 'internal/entry'], ['run', 'go run . status', 'Print the running entry']],
  },
];
// What earlier chats, which are deleted, have cost. The analytics keep it.
const EARLIER = [[1, 0.34], [3, 0.18], [6, 0.42], [8, 0.11], [13, 0.27], [16, 0.19]];

export function writeChats(dir, workspace) {
  const spent = EARLIER.map(([ago, cost]) => ({ at: day(ago, '10:30'), cost }));
  for (const c of CHATS) {
    const thread = join(dir, 'threads', c.id);
    mkdirSync(thread, { recursive: true });
    const messages = [{ role: 'user', content: c.question, timestamp: later(c.at, -70), ...(c.spec && { focused_spec: c.spec }) }];
    const output = c.output ?? (c.answer && claudeOutput(c, c.id, workspace));
    if (output) messages.push({ role: 'assistant', content: c.answer, timestamp: c.at, raw_output: output.map((l) => JSON.stringify(l)).join('\n') });
    writeFileSync(join(thread, 'messages.jsonl'), messages.map((m) => `${JSON.stringify(m)}\n`).join(''));
    if (c.cost) spent.push({ at: c.at, cost: c.cost });
  }
  writeFileSync(join(dir, 'threads.json'), JSON.stringify({ version: 1, threads: CHATS.map((c) => ({ id: c.id, name: c.name, created: later(c.at, -70), updated: c.at })) }, null, 2));
  writeFileSync(join(dir, 'active.json'), JSON.stringify({ active_thread_id: CHATS[0].id }));
  writeFileSync(join(dir, 'usage.jsonl'), spent.map(({ at, cost }, i) => {
    const { cache_creation_input_tokens: cache_creation_tokens, ...usage } = usageOf(cost);
    return `${JSON.stringify({ turn: i + 1, timestamp: at, ...usage, cache_creation_tokens, stop_reason: 'end_turn', sandbox: 'claude', sub_agent: 'agent-session' })}\n`;
  }).join(''));
}
