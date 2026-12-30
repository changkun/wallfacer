// The long film: one task from a wish to the merged change, in four parts. story.mjs holds its texts
// and what the agent does, story() below what the person does.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { ask, workspace } from './stage.mjs';
import { COMMENT, COMMENTED, PROJECT, TURNS, WISH } from './story.mjs';
import { TASK } from '../../frontend/scripts/ui-shots/ids.mjs';

const cues = process.env.FILM_CUES;
/** Lets the agent go on to a step, see agent.mjs. */
const cue = (n) => writeFileSync(join(cues, 'cue'), String(n));
const finished = (n) => () => Number(readFileSync(join(cues, 'done'), 'utf8')) >= n;

/** Its version for a window of a computer, or for a phone. */
export const lead = (phone) => ({
  phone, prepare, story,
  view: phone ? { width: 390, height: 760 } : { width: 1280, height: 800 },
  // While a merge removes the working copy, the server may fail to read its
  // commits; the page asks again as soon as the task is done.
  may: (r) => r.url().endsWith('/commits'),
});

/** A project of its own without work, room for a second agent, and a remote that main can be ahead of. */
async function prepare() {
  cue(0);
  writeFileSync(join(cues, 'done'), '0');
  const { here, folder } = await workspace();
  await ask('PUT', '/api/env', { max_parallel_tasks: 3 });
  // Another task at the same file would be told of this one.
  for (const task of [TASK.tags, TASK.signOut]) await ask('DELETE', `${here}/tasks/${task}`);
  const git = (...args) => execFileSync('git', ['-C', folder, ...args], { stdio: 'pipe' });
  git('init', '-q', '--bare', `${folder}.git`);
  git('remote', 'add', 'origin', `${folder}.git`);
  git('push', '-q', '-u', 'origin', 'main');
  const { id } = await ask('POST', `${here}/projects`, { name: PROJECT, goal: '' });
  return `/projects/${id}`;
}

async function story({ camera, page, phone, from, poster }) {
  const main = page.locator('main').last();
  const button = (text, within = page) => within.getByRole('button', { name: text, exact: typeof text === 'string' });
  const tab = (text) => main.getByRole('tab', { name: text });
  const waits = async () => await button('Merge').count() === 1;
  const [first, second] = TURNS.map((t) => t.steps.length + 1);
  // Beside the text, where the pointer rests on nothing that answers to it.
  const aside = { x: from.x + 480, y: from.y };

  camera.mark('ask');
  await camera.wait(0.7);
  await camera.press(page.getByRole('textbox').last()); // on a phone it is in the bar at the foot
  await camera.type(WISH);
  await camera.wait(0.3);
  await camera.press(button('Send'));
  await camera.wait(0.5);
  await camera.cut(async () => await button('Start', main).count() === 1, 'the proposal');
  await camera.wait(1.6);
  await camera.press(button('Start', main));
  await camera.wait(1.1);

  camera.mark('work');
  await camera.press(main.locator('.proposed a'));
  await camera.wait(0.5);
  await camera.press(tab('Activity'));
  await camera.move(aside);
  for (let n = 1; n < first; n++) {
    cue(n);
    // What the agent says takes longer to read than what it does.
    await camera.wait(TURNS[0].steps[n - 1][0] === 'say' ? 1.1 : 0.6);
    await camera.cut(finished(n), `step ${n}`);
  }
  cue(first);
  await camera.cut(waits, 'the end of the first turn');
  await camera.press(tab('Overview'));
  await camera.wait(1.6);

  camera.mark('look');
  const line = main.locator('.diff-line', { hasText: COMMENTED });
  const shown = () => camera.cut(async () => await line.count() === 1, 'the diff');
  if (phone) {
    // There the files are a list, and one is opened.
    await camera.press(tab('Changes'));
    await camera.wait(0.9);
    await camera.press(button(/internal\/cli\/cli\.go/, main), {}, shown);
  } else {
    await camera.press(tab('Changes'), {}, shown);
  }
  await camera.wait(0.8);
  await camera.scroll(line, phone ? 300 : 260);
  await camera.wait(0.3);
  await camera.press(line.locator('.diff-line__add'));
  await camera.wait(0.2);
  await camera.type(COMMENT);
  await camera.wait(0.3);
  await camera.still(poster);
  await camera.press(button('Comment'));
  await camera.wait(0.4);
  await camera.press(button(/^Send with/));
  const sent = Date.now();
  await camera.cut(async () => !await waits(), 'the second turn');
  await camera.move(aside);
  for (let n = first + 1; n < first + second; n++) {
    cue(n);
    await camera.wait(0.3);
    await camera.cut(finished(n), `step ${n}`);
  }
  // For ten seconds the server may answer with the changes it has read before.
  await camera.cut(() => Date.now() > sent + 10_500, 'the changes to be read again');
  cue(first + second);
  await camera.cut(waits, 'the end of the second turn');
  await camera.cut(async () => await main.getByText('there are no entries for').count() > 0, 'the second diff');
  await camera.wait(1.6);

  camera.mark('merge');
  await camera.press(button('Merge'));
  await camera.wait(0.4);
  await camera.cut(async () => !await waits() && await main.getByText(/^Done/).count() > 0, 'the merge');
  await camera.wait(1.2);
  await camera.press(page.getByRole('link', { name: PROJECT }).last());
  await camera.wait(0.3);
  await camera.move(from);
  await camera.wait(2);
}
