// The agent of the film. It does the task of story.mjs for real, in the working
// copy that the server gives it: it changes the files, runs the tests, and
// prints what Claude Code would print. Every other prompt of the demo goes to
// the agent of the pictures.
//
// The camera decides when a step comes: the agent waits until the number in
// $FILM_CUES/cue has reached the step, and writes the last step that it has
// finished into $FILM_CUES/done. The steps of both turns are counted through.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { setTimeout as pause } from 'node:timers/promises';
import { claudeOutput } from '../../frontend/scripts/ui-shots/seed/write-task.mjs';
import { COMMIT, PHASES, TITLE, TURNS } from './story.mjs';

const SESSION = '7a3c51de-90b4-4c1e-8f27-5b1d6e0a9c42';
const OURS = '`tally list website` should print';

const args = process.argv.slice(2);
const after = (name) => (args.includes(name) ? args[args.indexOf(name) + 1] : undefined);
const prompt = after('-p') ?? '';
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

async function cued(n) {
  while (Number(readFileSync(join(cues, 'cue'), 'utf8')) < n) await pause(10);
}

async function work(turn) {
  const before = TURNS.slice(0, turn).reduce((n, t) => n + t.steps.length + 1, 0);
  const { steps, answer, cost } = TURNS[turn];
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
  await cued(before + steps.length + 1);
  end.forEach(print);
}

const say = (text) => claudeOutput({ steps: [], answer: text, cost: 0.004 }, SESSION, process.cwd()).forEach(print);
const ours = prompt.includes(OURS) || prompt.includes(TURNS[0].steps[0][1]);

if (after('--resume') === SESSION) await work(1);
else if (ours && /^Respond with ONLY a 2-5 word title/.test(prompt)) say(TITLE);
else if (ours && /^Write a git commit message/.test(prompt)) say(COMMIT);
else if (ours && /^You are analyzing the execution trace/.test(prompt)) {
  const turns = Number(readFileSync(join(cues, 'done'), 'utf8')) > TURNS[0].steps.length ? 2 : 1;
  say(JSON.stringify({ phases: PHASES.slice(0, turns).map((phase) => ({ timestamp: new Date().toISOString(), ...phase })) }));
} else if (ours && !/^You are /.test(prompt)) await work(0);
else await import('../../frontend/scripts/ui-shots/agent.mjs');
