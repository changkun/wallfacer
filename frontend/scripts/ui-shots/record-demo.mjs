// Records what the server says on the demo data, for the demo of the website: `make demo-answers`.
// It asks for everything there is of each kind, and then opens the pages of the console to see
// what else they want. What it writes holds nothing of this computer.
//
//   demo.sh node record-demo.mjs --out <frontend/demo/recording> --from <frontend/demo>
import { mkdir, readdir, rm, writeFile } from 'node:fs/promises';
import { hostname } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from 'playwright';
import { FOLDER, cleaner, leaksIn } from './clean.mjs';
import { LEFT_OUT, PAGES, TASK_PAGES } from './demo-pages.mjs';
import { errorsInProduction } from './production.mjs';
import { wasRead } from './review.mjs';
import { arg, inParallel } from './scenes.mjs';

const { BASE: base } = process.env;
const [out, from] = [arg('out'), arg('from')];
const load = (file) => import(pathToFileURL(join(from, file)).href);
const [{ markClock, markTimes }, { nameOf, partOf, pictureFile }] = await Promise.all([load('clock.ts'), load('address.ts')]);
const NOW = new Date();

/** What a page has asked for and has no answer to yet. */
const unanswered = new WeakMap();
const QUIET = 500;
/** Waits until a page has every answer and has asked for nothing more for a while. On a busy computer an answer takes longer than that. */
async function settled(page) {
  const asked = unanswered.get(page);
  for (let quiet = 0, waited = 0; quiet < QUIET; waited += 50) {
    if (waited > 60_000) throw new Error(`no answer: ${[...asked].map((request) => request.url()).join(', ')}`);
    await page.waitForTimeout(50);
    quiet = asked.size ? 0 : quiet + 50;
  }
}

const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN });
async function open(address) {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  const page = await context.newPage();
  await errorsInProduction(page);
  await wasRead(page);
  const asked = new Set();
  unanswered.set(page, asked);
  page.on('request', (request) => { if (request.url().startsWith(`${base}/api/`)) asked.add(request); });
  for (const end of ['requestfinished', 'requestfailed']) page.on(end, (request) => { asked.delete(request); });
  page.on('response', (response) => { got.push(take(response)); });
  await page.goto(base + address);
  await page.locator('.app-main').first().waitFor();
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]'));
  return page;
}

// ---- What is asked and answered

const answers = new Map();
const pictures = new Map();
const got = [];
/** What the demo makes itself, or has from the repository. */
const OWN = /^\/api\/(docs-asset|docs\/|docs-search|debug|live)|^\/tasks\/[^/]+\/shipping$/;
/** The part of an answer that is not its text. */
const HEADERS = ['content-type', 'etag', 'x-file-binary', 'x-file-size'];

async function take(response) {
  const request = response.request();
  const { origin, pathname, searchParams } = new URL(response.url());
  if (request.method() !== 'GET' || origin !== base || !pathname.startsWith('/api/')) return;
  const name = nameOf(pathname, searchParams);
  if (OWN.test(name) || /\/(logs|output)(\?|$)/.test(name)) return;
  const body = await response.body().catch(() => null); // the page was closed before it had come
  if (!body || answers.has(name)) return;
  const all = await response.allHeaders();
  const type = all['content-type'] ?? '';
  if (/^(image|audio|font)\//.test(type)) {
    pictures.set(pictureFile(name), body);
    answers.set(name, { picture: pictureFile(name), headers: headersOf(all) });
    return;
  }
  const answer = response.status() === 200 ? {} : { status: response.status() };
  answers.set(name, type.includes('json')
    ? { ...answer, json: JSON.parse(body.toString() || 'null') }
    : { ...answer, headers: headersOf(all), text: body.toString() });
}
const headersOf = (all) => Object.fromEntries(HEADERS.filter((name) => all[name]).map((name) => [name, all[name]]));

/** Asks from inside the page, where also what the pictures invent for GitHub is answered. */
const ask = (page, paths) => page.evaluate(async (all) => {
  const headers = { Authorization: `Bearer ${window.__WALLFACER__.serverApiKey}` };
  const queue = [...all];
  await Promise.all(Array.from({ length: 6 }, async () => { while (queue.length) await fetch(queue.shift(), { headers }).then((r) => r.arrayBuffer()); }));
}, paths);
const read = (page, path) => page.evaluate(async (at) => (await fetch(at, { headers: { Authorization: `Bearer ${window.__WALLFACER__.serverApiKey}` } })).json(), path);

/** What the streams say: from their beginning to their end, or until nothing has come for a while. */
const follow = (page, paths) => page.evaluate((all) => new Promise((done) => {
  const socket = new WebSocket(`${location.origin.replace('http', 'ws')}/api/live?token=${encodeURIComponent(window.__WALLFACER__.serverApiKey)}`);
  socket.binaryType = 'arraybuffer';
  const said = all.map(() => ({ status: 0, text: '', ended: false }));
  const readers = all.map(() => new TextDecoder());
  let quiet;
  const wait = () => {
    clearTimeout(quiet);
    if (said.every((s) => s.ended)) over();
    else quiet = setTimeout(over, 2500);
  };
  const over = () => { socket.close(); done(Object.fromEntries(all.map((path, i) => [path, said[i]]))); };
  socket.onopen = () => { all.forEach((path, i) => socket.send(JSON.stringify({ open: i + 1, path }))); wait(); };
  socket.onmessage = ({ data }) => {
    if (typeof data === 'string') {
      const { stream, status, ended } = JSON.parse(data);
      if (stream && status) said[stream - 1].status = status;
      if (stream && ended) said[stream - 1].ended = true;
    } else said[new DataView(data).getUint32(0) - 1].text += readers[new DataView(data).getUint32(0) - 1].decode(new Uint8Array(data, 4), { stream: true });
    wait();
  };
}), paths);

// ---- Everything there is of each kind

const page = await open('/board');
const { workspaces: [workspace], active } = await read(page, '/api/workspaces');
const ws = `/api/o/${workspace.org}/w/${active?.id ?? active ?? workspace.id}`;
const folder = workspace.folders[0];
const query = (of) => `?${new URLSearchParams(of)}`;

const tasks = [...await read(page, `${ws}/tasks`), ...((await read(page, `${ws}/tasks/archived`)).tasks ?? [])];
const ofTasks = tasks.flatMap(({ id, hooks = [] }) => [
  '', ...['comments', 'commits', 'diff', 'events?after=0&limit=1000', 'evidence', 'oversight', 'pr', 'spans', 'turn-usage'].map((what) => `/${what}`),
  ...hooks.filter((h) => h.kind !== 'command').map((h) => `/hooks/${h.id}/verdict`),
].map((what) => `${ws}/tasks/${id}${what}`));

const evidence = (await Promise.all(tasks.map(async ({ id }) => ((await read(page, `${ws}/tasks/${id}/evidence`)).requirements ?? []).flatMap(({ file }) => (file ? [`${ws}/tasks/${id}/evidence/${encodeURIComponent(file)}`] : []))))).flat();

const files = (await read(page, `${ws}/files`)).files ?? [];
const inside = files.map((name) => name.replace(/^[^/]+\//, ''));
const folders = [...new Set(inside.flatMap((path) => path.split('/').slice(0, -1).map((_, i, all) => all.slice(0, i + 1).join('/'))))];
const ofFiles = [
  ...inside.map((path) => `file${query({ workspace: folder, path: `${folder}/${path}` })}`), ...inside.map((path) => `blame${query({ workspace: folder, path: `${folder}/${path}` })}`),
  ...['', ...folders].map((path) => `tree${query({ workspace: folder, path: path ? `${folder}/${path}` : folder })}`),
].map((what) => `${ws}/explorer/${what}`);

const specs = (await read(page, `${ws}/specs/tree`)).nodes ?? [];
const ofSpecs = specs.flatMap(({ path }) => [`explorer/file${query({ workspace: folder, spec: path })}`, `specs/changes${query({ workspace: folder, path })}`]).map((what) => `${ws}/${what}`);

const notes = (await read(page, `${ws}/notes`)).notes ?? [];
const ofNotes = notes.flatMap(({ id }) => ['', '/transcript'].map((what) => `${ws}/notes/${encodeURIComponent(id)}${what}`));
const { threads: everyChat } = await read(page, `${ws}/agent/sessions?includeArchived=true`);
const threads = everyChat.filter(({ id }) => !LEFT_OUT.includes(id));
const ofChats = threads.map(({ id }) => `${ws}/agent/messages?thread=${id}`);
const slugs = async (what) => (await read(page, `/api/${what}`)).map(({ slug }) => `/api/${what}/${slug}`);
const span = { from: new Date(NOW.getTime() - 45 * 86_400_000).toISOString(), to: new Date(NOW.getTime() + 45 * 86_400_000).toISOString() };

const ofShipping = [
  ...['v0.4.0', 'v0.3.2'].map((release) => `changes${query({ folder, release })}`), `releases${query({ folder, before: 'v0.2.0' })}`, ...[42, 39].map((number) => `reviews${query({ folder, number })}`), `checks/71/log${query({ folder })}`,
].map((what) => `${ws}/shipping/${what}`);
const { errors } = await read(page, `${ws}/production`);

await ask(page, [
  ...ofShipping, ...errors.map(({ source, fault }) => `${ws}/production/sources/${source}/errors/${fault.id}`), `${ws}/agent/starts`, `${ws}/git/branches${query({ workspace: folder })}`,
  ...ofTasks, ...evidence, ...ofFiles, ...ofSpecs, ...ofNotes, ...ofChats, ...await slugs('agents'),
  ...['archived', 'behind', 'deleted', 'sizes', 'to-look-at'].map((what) => `${ws}/tasks/${what}`),
  `${ws}`, `${ws}/tasks`, `${ws}/stats`, `${ws}/debug/spans`, `${ws}/routines/runs${query(span)}`, `/api/schedule${query(span)}`,
  `${ws}/graph`, `${ws}/graph?archived=1`, `${ws}/explorer/task-prompts`, `${ws}/explorer/task-prompts?status=backlog%2Cwaiting`,
]);

const streams = ['/tasks/stream', '/specs/stream', '/git/stream', '/comments/stream', ...tasks.flatMap(({ id }) => [`/tasks/${id}/logs?format=events&after=0`, `/tasks/${id}/logs?last=400000`]), ...tasks.flatMap(({ id, hooks = [] }) => hooks.filter((h) => h.kind === 'command').map((h) => `/tasks/${id}/hooks/${h.id}/output`))];
const said = await follow(page, streams.map((path) => ws + path));

// ---- What the pages want beside that

const failed = [];
await inParallel([...PAGES, ...TASK_PAGES], 4, async (address) => {
  try {
    const one = await open(address.replace(FOLDER, '/agentlog'));
    await settled(one);
    await one.unrouteAll({ behavior: 'ignoreErrors' });
    await one.context().close();
  } catch (e) { failed.push(`${address}: ${e.message.split('\n')[0]}`); }
});
await Promise.all(got);
await browser.close();
if (failed.length) throw new Error(`pages that did not open:\n${failed.join('\n')}`);

// ---- What is kept

// How another device would find this computer.
answers.get('/api/devices').json.ways = [{ by: 'name', address: 'http://studio.local:8080', encrypted: false }, { by: 'network', address: 'http://192.168.1.20:8080', encrypted: false }];
answers.get('/agent/sessions?includeArchived=true').json.threads = threads;
answers.get('/api/workspaces').json.started_in = { folder, branch: 'main' };

// The demo data has Claude Code and Codex, and Wallfacer has an agent of its own. Any other
// program is one of this computer.
const others = answers.get('/api/config').json.models.flatMap(({ programs }) => programs).filter(({ id, ready }) => ready && !['claude', 'codex', 'topos'].includes(id));
if (others.length) throw new Error(`the recording has programs of this computer: ${others.map(({ name }) => name).join(', ')}`);
answers.get('/api/calendars').json.mac = true; // whichever system this is

// A meeting of every day is at its hour today as well.
for (const [name, { json }] of answers) {
  if (!name.startsWith('/api/schedule?')) continue;
  const often = (event) => json.events.filter(({ uid }) => uid === event.uid).length > 1;
  for (const event of json.events.filter(often)) for (const when of ['occurrence', 'start', 'end']) if (event[when]?.includes('T')) event[when] = markClock(event[when], NOW);
}

const kept = answers.get('/').json.pages.split('/').at(-2);
const clean = cleaner({ folder, workspace: workspace.id, kept, port: new URL(base).port, computer: hostname() });
const parts = {};
/** The demo data begins some of its work only when it starts. For a visitor that has gone on for a few minutes. */
const aged = (text) => text.replace(/(?<=@\{m?s-)([0-3](?:\.\d+)?)(?=\})/g, (seconds) => String(Math.round(Number(seconds) * 75_000) / 1000));
const keep = (name, answer) => {
  const plain = name.split(/(?<=[?&=])/).map(clean).join('');
  (parts[partOf(name)] ??= {})[plain] = JSON.parse(aged(JSON.stringify(markTimes(clean(answer), NOW))));
};
const byName = [...answers].sort(([a], [b]) => (a < b ? -1 : 1));
for (const [name, answer] of byName) if (!/[?&](from|to)=/.test(name) && !LEFT_OUT.some((id) => name.includes(id))) keep(name, answer);
for (const [name, answer] of byName) if (/^\/(api\/schedule|routines\/runs)\?/.test(name) && name.includes(span.from)) keep(name.split('?')[0], answer);
for (const [path, answer] of Object.entries(said)) keep(nameOf(new URL(path, base).pathname, new URL(path, base).searchParams), { stream: answer.text, ...(answer.ended && { ended: true }) });

/** One answer on a line, so that a change of the recording can be read. */
const linesOf = (part) => Object.entries(part).sort(([a], [b]) => (a < b ? -1 : 1)).map(([name, answer]) => `${JSON.stringify(name)}: ${JSON.stringify(answer)}`);
const texts = Object.entries(parts).map(([name, part]) => [`${name}.json`, `{\n${linesOf(part).join(',\n')}\n}\n`]);
const leaks = texts.flatMap(([name, text]) => leaksIn(text, hostname()).map((leak) => `${name}: ${leak}`));
if (leaks.length) throw new Error(`the recording holds something of this computer:\n${leaks.join('\n')}`);

await mkdir(out, { recursive: true });
// The drawing is exported from Excalidraw by hand and stays.
for (const name of await readdir(out)) if (name !== 'drawing.svg') await rm(join(out, name), { recursive: true });
await mkdir(join(out, 'pictures'));
for (const [name, text] of texts) await writeFile(join(out, name), text);
for (const [name, body] of pictures) await writeFile(join(out, 'pictures', name), body);
console.log(texts.map(([name, text]) => `${name} ${Math.round(text.length / 1024)} KB`).join('\n'));
