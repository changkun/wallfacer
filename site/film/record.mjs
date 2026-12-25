// Records the film once, in one of its four versions. demo.sh runs it beside
// the console; record.sh runs demo.sh. The story is in four parts, written
// down in story() as what the person does.
//
//   node record.mjs --name desktop --out <folder>
//
// It leaves <name>.mkv, without loss, <name>.png for the poster, and
// <name>.json with the times of the parts.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { Camera, FPS } from './camera.mjs';
import { COMMENT, COMMENTED, PROMPT, TITLE, TURNS } from './story.mjs';
import { TASK } from '../../frontend/scripts/ui-shots/ids.mjs';

// demo.sh starts this in the folder that holds Playwright.
const { chromium } = createRequire(join(process.cwd(), 'here.js'))('playwright');

const option = (name) => process.argv[process.argv.indexOf(`--${name}`) + 1];
const [name, out, base, cues] = [option('name'), option('out'), process.env.BASE, process.env.FILM_CUES];
const phone = name.startsWith('phone');
const dark = name.endsWith('-dark');

/** Lets the agent go on to a step, see agent.mjs. */
const cue = (n) => writeFileSync(join(cues, 'cue'), String(n));
const finished = (n) => () => Number(readFileSync(join(cues, 'done'), 'utf8')) >= n;
cue(0);
writeFileSync(join(cues, 'done'), '0');

await prepare();
const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN });
const context = await browser.newContext({
  viewport: phone ? { width: 390, height: 760 } : { width: 1280, height: 800 },
  deviceScaleFactor: 2, colorScheme: dark ? 'dark' : 'light', isMobile: phone, hasTouch: phone,
});
await context.addInitScript((t) => { if (window === top) localStorage.setItem('wallfacer-theme', t); }, dark ? 'dark' : 'light');
const START = { x: 700, y: 560 };
const camera = await Camera.open(context, { phone, start: START, master: join(out, `${name}.mkv`) });
const { page } = camera;
const faults = [];
page.on('pageerror', (e) => faults.push(e.message));
// While a merge removes the working copy, the server may fail to read its
// commits; the page asks again as soon as the task is done.
page.on('response', (r) => { if (r.status() >= 400 && !r.url().endsWith('/commits')) faults.push(`${r.request().method()} ${r.url()} answered ${r.status()}`); });

await page.goto(`${base}/board`);
await page.locator('.task-card').first().waitFor();
await page.waitForTimeout(1500);
await page.evaluate(() => document.fonts.ready);
if (!phone) await page.mouse.move(START.x, START.y);
await camera.hold();
try {
  await story();
} catch (e) {
  await page.screenshot({ path: join(out, `${name}-stopped.png`) }).catch(() => {});
  throw e;
}
await camera.close();
await browser.close();
const parts = Object.fromEntries(camera.marks.map((m) => [m.name, m.start]));
writeFileSync(join(out, `${name}.json`), JSON.stringify({ seconds: Math.round((camera.frames / FPS) * 100) / 100, parts }, null, 2));
if (faults.length) throw new Error(`something went wrong in the page:\n${faults.join('\n')}`);

/** The board as the film finds it: room for a second agent, a remote that main can be ahead of, and nothing that has failed. */
async function prepare() {
  const key = /serverApiKey:\s*"([^"]*)"/.exec(await (await fetch(base)).text())?.[1];
  const ask = async (method, path, body) => {
    const answer = await fetch(base + path, { method, headers: { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
    if (!answer.ok) throw new Error(`${method} ${path} answered ${answer.status}: ${await answer.text()}`);
    return answer;
  };
  const { workspaces: [folder] } = await (await ask('GET', '/api/config')).json();
  await ask('PUT', '/api/env', { max_parallel_tasks: 3 });
  await ask('DELETE', `/api/tasks/${TASK.tags}`);
  const git = (...args) => execFileSync('git', ['-C', folder, ...args], { stdio: 'pipe' });
  git('init', '-q', '--bare', `${folder}.git`);
  git('remote', 'add', 'origin', `${folder}.git`);
  git('push', '-q', '-u', 'origin', 'main');
}

async function story() {
  const button = (text, options = {}) => page.getByRole('button', { name: text, exact: typeof text === 'string', ...options });
  const card = page.locator('.task-card', { hasText: TITLE });
  const task = page.getByRole('dialog');
  const tab = (text) => task.getByRole('tab', { name: text });
  const state = (text) => async () => (await task.locator('.pill').first().innerText()).toLowerCase() === text;
  // Beside the changes, where the pointer rests on nothing that answers to it.
  const aside = async () => {
    const box = await task.locator('.open-task__main').boundingBox();
    return { x: box.x + box.width - 9, y: 520 };
  };
  const [first, second] = TURNS.map((t) => t.steps.length + 1);

  camera.mark('write');
  await camera.wait(0.7);
  await camera.press(button('New task').first());
  await camera.wait(0.4);
  await camera.type(PROMPT);
  await camera.wait(0.35);
  await camera.press(button('Add the task'), {}, () => camera.cut(async () => await card.count() === 1, 'the title of the card'));
  await camera.wait(0.7);
  await camera.press(card.getByRole('button', { name: 'Start' }));

  camera.mark('work');
  if (phone) await camera.press(page.getByRole('navigation', { name: 'Columns' }).getByRole('button', { name: 'In progress' }));
  await camera.wait(0.8);
  await camera.press(card.getByRole('link'));
  await camera.move({ x: 600, y: 660 });
  await camera.wait(0.2);
  for (let n = 1; n < first; n++) {
    cue(n);
    // What the agent says takes longer to read than what it does.
    await camera.wait(TURNS[0].steps[n - 1][0] === 'say' ? 1.1 : 0.7);
    await camera.cut(finished(n), `step ${n}`);
  }
  cue(first);
  await camera.cut(state('waiting'), 'the end of the first turn');
  await task.locator('.open-task').evaluate((el) => { el.scrollTop = 0; });
  await camera.wait(0.9);

  camera.mark('look');
  const line = task.locator('.diff-line', { hasText: COMMENTED });
  await camera.press(tab('Changes'), {}, () => camera.cut(async () => await line.count() === 1, 'the diff'));
  await camera.wait(1);
  await camera.scroll(line, phone ? 300 : 260);
  await camera.wait(0.4);
  await camera.press(line.locator('.diff-line__add'));
  await camera.wait(0.2);
  await camera.type(COMMENT);
  await camera.wait(0.3);
  await camera.still(join(out, `${name}.png`));
  await camera.press(task.locator('.diff-comment').getByRole('button', { name: 'OK' }));
  await camera.wait(0.2);
  await camera.move(await aside());
  const send = task.getByRole('button', { name: /^Send with/ });
  await camera.scroll(send);
  await camera.press(send);
  const sent = Date.now();
  await camera.cut(state('in progress'), 'the second turn');
  await camera.move(await aside());
  await camera.scroll(line, phone ? 300 : 260);
  for (let n = first + 1; n < first + second; n++) {
    cue(n);
    await camera.wait(0.3);
    await camera.cut(finished(n), `step ${n}`);
  }
  // For ten seconds the server may answer with the changes it has read before.
  await camera.cut(() => Date.now() > sent + 10_500, 'the changes to be read again');
  cue(first + second);
  await camera.cut(state('waiting'), 'the end of the second turn');
  await camera.cut(async () => await task.getByText('there are no entries for').count() > 0, 'the second diff');
  await camera.wait(1.6);

  camera.mark('accept');
  // At its right end, where no other button takes its place.
  const done = task.getByRole('button', { name: 'Done' });
  if (phone) await camera.scroll(done, 14);
  await camera.press(done, { dx: 0.93 });
  await camera.wait(0.4);
  await camera.cut(state('done'), 'the merge');
  const commit = task.locator('.commit').first();
  await camera.cut(async () => await commit.count() === 1, 'the commit');
  if (!phone) await camera.cut(async () => await page.locator('.branch-count').count() === 1, 'the commit that main is ahead');
  await camera.scroll(commit, 60);
  await camera.wait(1.2);
  await camera.press(task.getByRole('button', { name: 'Close' }).first());
  if (phone) await camera.press(page.getByRole('navigation', { name: 'Columns' }).getByRole('button', { name: 'Done' }));
  await camera.wait(0.3);
  await camera.move(START);
  await camera.wait(2);
}
