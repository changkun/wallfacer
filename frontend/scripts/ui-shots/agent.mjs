// The agent of the demo. The server starts it in the place of Claude Code and
// Codex, and it prints what they would, without calling a model. A task that is
// about signing out goes on until it is stopped, so that there is one at work
// while somebody looks; everything else is answered at once.
import { writeFileSync } from 'node:fs';
import { claudeOutput, usageOf } from './seed/write-task.mjs';

const args = process.argv.slice(2);
const after = (name) => (args.includes(name) ? args[args.indexOf(name) + 1] : undefined);
if (args.includes('--help') || args.includes('--version')) {
  console.log('the stand-in agent of the demo');
  process.exit(0);
}

// Somebody is signed in to both programs.
if (args.at(-1) === 'status') {
  console.log(JSON.stringify({ loggedIn: true, authMethod: 'claude.ai', email: 'mara@example.com', subscriptionType: 'max' }));
  process.exit(0);
}

const codex = args[0] === 'exec';
const { PROMPT: prompt } = await import('./seed/prompt.mjs');
const session = after('--resume') ?? `demo-${process.pid}`;
const print = (line) => console.log(JSON.stringify(line));

const WORK = [
  ['think', 'Signing out only removes the file today. The token stays valid at the server until it expires.', 320],
  ['say', 'The identity server has an address for this: `POST /revoke`. I will call it before the file is removed.'],
  ['read', 'internal/oauth/client.go'], ['search', 'c.post(', 'internal/oauth'],
  ['write', 'internal/oauth/revoke.go', 'package oauth'],
  ['edit', 'internal/cli/auth.go', 'os.Remove(tokenFile())', 'client.Revoke(ctx, token)'],
  ['run', 'go test ./internal/oauth', 'Run the tests of the sign-in'],
  ['fails', '--- FAIL: TestRevoke (0.00s)\n    revoke_test.go:31: the form has no token\nFAIL'],
  ['say', 'The form lacked the token itself. The file has to be read before it is removed.'],
  ['edit', 'internal/cli/auth.go', 'client.Revoke(ctx, Token{})', 'client.Revoke(ctx, token)'],
  ['run', 'go test ./internal/oauth', 'Run the tests of the sign-in again'],
  ['write', 'internal/cli/auth_test.go', 'package cli'],
  ['say', 'Signing out has to work without a network as well, so a failed call is only reported.'],
  ['run', 'go test -race -count=50 ./...', 'Run all tests 50 times'],
];

const ANSWERS = [
  [/^Respond with ONLY a 2-5 word title/, 'A small change'],
  [/^Write a git commit message/, 'tally: a small change'],
  [/^Write a brief for a person/, 'The event is about the export.\n\n## Still open\n\n- Does the accountant need whole months?'],
  [/^You are analyzing the execution trace/, JSON.stringify({ phases: [{ timestamp: new Date().toISOString(), title: 'Make the change', summary: 'The agent read the code and made the change.' }] })],
  [/newer version of Go/, 'Go 1.27.5 is the newest version, and go.mod has it.'],
];
/** An agent that checks something is asked for a verdict, in a line of its own. */
const VERDICT = /only PASS or FAIL|verdict: PASS|Reply with PASS/.test(prompt) ? '\n\nPASS' : '';

if (/tally logout|Tell the server/.test(prompt) && !ANSWERS.some(([asked]) => asked.test(prompt)) && !codex) {
  for (const line of claudeOutput({ steps: WORK, answer: '', cost: 0.1 }, session, process.cwd()).slice(0, -3)) {
    print(line);
    await new Promise((done) => { setTimeout(done, 90); });
  }
  // Until the server stops it, or is gone itself.
  const parent = process.ppid;
  setInterval(() => { if (process.ppid !== parent) process.exit(0); }, 1000);
} else {
  const answer = (ANSWERS.find(([asked]) => asked.test(prompt))?.[1] ?? 'This is the demo, so no agent has worked on it.') + VERDICT;
  const file = after('--output-last-message');
  if (file) writeFileSync(file, answer);
  if (codex) {
    const { cost_usd: _, ...usage } = usageOf(0.01);
    [{ type: 'thread.started', thread_id: session }, { type: 'item.completed', item: { id: 'item_0', type: 'agent_message', text: answer } }, { type: 'turn.completed', usage }].forEach(print);
  } else {
    claudeOutput({ steps: [], answer, cost: 0.01 }, session, process.cwd()).forEach(print);
  }
}
