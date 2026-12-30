// The agent of the films. It does the task of story.mjs for real, in the working
// copy that the server gives it: it changes the files, runs the tests, and
// prints what Claude Code would print. In the short films it says what answers.mjs
// has for them. Every other prompt of the demo goes to the agent of the pictures.
//
// The camera decides when a step comes: the agent waits until the number in
// $FILM_CUES/cue has reached the step, and writes the last step that it has
// finished into $FILM_CUES/done. The steps of both turns are counted through.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { setTimeout as pause } from 'node:timers/promises';
import { claudeOutput } from '../../frontend/scripts/ui-shots/seed/write-task.mjs';
import { PROMPT as prompt } from '../../frontend/scripts/ui-shots/seed/prompt.mjs';
import { ANSWERS } from './answers.mjs';
import { COMMIT, LOOKED, PHASES, PROPOSAL, TASK_TEXT, TITLE, TURNS, WISH } from './story.mjs';

const SESSION = '7a3c51de-90b4-4c1e-8f27-5b1d6e0a9c42';
const CHAT = '2f8b0c6e-4d1a-4b7f-9e35-c0a7d6413f58';

const args = process.argv.slice(2);
const after = (name) => (args.includes(name) ? args[args.indexOf(name) + 1] : undefined);
const print = (line) => console.log(JSON.stringify(line));
const cues = process.env.FILM_CUES;

/** Does what a step says and returns what the tool would have answered. */
function act([kind, what, detail, to]) {
  const file = join(process.cwd(), what);
  switch (kind) {
    case 'read': return readFileSync(file, 'utf8');
    case 'edit': {
      const text = readFileSync(file, 'utf8');
      if (!text.includes(detail)) throw new Error(`${what} has no ${JSON.stringify(detail)}`);
      writeFileSync(file, text.replace(detail, () => to));
      return `The file ${what} has been updated.`;
    }
    case 'write':
      writeFileSync(file, detail);
      return `The file ${what} has been written.`;
    case 'run': return execFileSync('sh', ['-c', what], { encoding: 'utf8' });
    default: throw new Error(`no such step: ${kind}`);
  }
}

/** Writes how each requirement was checked to where the server asks for it, see internal/prompts/evidence.tmpl. */
function show(requirements) {
  const kept = join(cues, 'evidence');
  const asked = /Write that to (\S+), which is outside/.exec(args.join('\n'))?.[1];
  if (asked) writeFileSync(kept, asked); // a turn that goes on is not told again
  const checked = requirements.map(([says, run]) => ({ says, by: 'test', run, after: act(['run', run]) }));
  writeFileSync(readFileSync(kept, 'utf8'), JSON.stringify({ requirements: checked }));
}

async function cued(n) {
  while (Number(readFileSync(join(cues, 'cue'), 'utf8')) < n) await pause(10);
}

async function work(turn) {
  const before = TURNS.slice(0, turn).reduce((n, t) => n + t.steps.length + 1, 0);
  const { steps, answer, cost, shown } = TURNS[turn];
  const lines = (step) => claudeOutput({ steps: [step], answer: '', cost: 0 }, SESSION, process.cwd()).slice(1, -2);
  const [begin, ...end] = claudeOutput({ steps: [], answer, cost }, SESSION, process.cwd());
  let output = '';
  print(begin);
  for (const [i, [kind, ...rest]] of steps.entries()) {
    const n = before + i + 1;
    await cued(n);
    const step = [kind, ...rest.map((part) => (typeof part === 'function' ? part(output.trim().split(/\s+/).slice(0, 2).join(' ')) : part))];
    const [first, result] = lines(step);
    if (result) first.message.content[0].id = result.message.content[0].tool_use_id = `toolu_${String(n).padStart(4, '0')}`;
    print(first);
    if (result) {
      output = act(step);
      result.message.content[0].content = output;
      print(result);
    }
    writeFileSync(join(cues, 'done'), String(n));
  }
  show(shown);
  await cued(before + steps.length + 1);
  end.forEach(print);
}

const say = (text) => claudeOutput({ steps: [], answer: text, cost: 0.004 }, SESSION, process.cwd()).forEach(print);
const ours = prompt.includes(TASK_TEXT.split('\n')[0]) || prompt.includes(TURNS[0].steps[0][1]);
const chats = prompt.includes(WISH);
const known = ANSWERS.find(({ asked }) => prompt.includes(asked));
const wantsTitle = /^Respond with ONLY a 2-5 word title/.test(prompt);

if (after('--resume') === SESSION) await work(1);
else if (chats && wantsTitle) say(TITLE);
else if (chats) claudeOutput({ steps: LOOKED.map((file) => ['read', file]), answer: PROPOSAL, cost: 0.02 }, CHAT, process.cwd()).forEach(print);
else if (ours && /^Write a git commit message/.test(prompt)) say(COMMIT);
else if (ours && /^You are analyzing the execution trace/.test(prompt)) {
  const turns = Number(readFileSync(join(cues, 'done'), 'utf8')) > TURNS[0].steps.length ? 2 : 1;
  say(JSON.stringify({ phases: PHASES.slice(0, turns).map((phase) => ({ timestamp: new Date().toISOString(), ...phase })) }));
} else if (ours && !/^You are /.test(prompt)) await work(0);
else if (known && wantsTitle) say(known.title);
else if (known?.answer) say(known.answer);
else if (known) {
  const server = process.ppid;
  setInterval(() => { if (process.ppid !== server) process.exit(0); }, 1000); // until the server stops it, or is gone itself
} else await import('../../frontend/scripts/ui-shots/agent.mjs');
