// Opens every page in the demo of the website and plays its four stories to their end, light,
// dark and as wide as a phone, and does what a visitor may do besides. It fails on something
// that nobody recorded, on a request that leaves the window, and on an error in the browser or
// on the page.
//
//   node demo-check.mjs --demo <site/dist/demo> [--only pages|around|ask|review|automate|release|freely] [--views 'light;phone'] [--shots <folder>]
import { mkdirSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { chromium } from 'playwright';
import { PAGES, TASK_PAGES } from './demo-pages.mjs';
import { serve } from './demo-serve.mjs';
import { STORIES } from './demo-stories.mjs';
import { BROWSER, arg, inParallel } from './scenes.mjs';

const VIEWS = [
  { name: 'light', width: 1280, height: 800, theme: 'light' },
  { name: 'dark', width: 1280, height: 800, theme: 'dark' },
  { name: 'phone', width: 390, height: 780, theme: 'light' },
];
const AT_ONCE = 6;
/** What a visitor loads at most until a story can be used, compressed as a web server does it. */
const MOST_KB = 1200;
const only = arg('only', '').split(',').filter(Boolean);
const wanted = arg('views', '').split(';').filter(Boolean);
const shots = arg('shots', '');
if (shots) mkdirSync(shots, { recursive: true });

const site = await serve(arg('demo'));
const browser = await chromium.launch(BROWSER);

/** What each window is still loading. `networkidle` would also wait for frames of a page that was left. */
const loading = new WeakMap();

/** A window with the demo, and what goes wrong in it. */
async function open({ width, height, theme }, address, ready = '.app-main') {
  const context = await browser.newContext({ viewport: { width, height }, colorScheme: theme, reducedMotion: 'reduce', timezoneId: 'Europe/Berlin' });
  context.setDefaultTimeout(6000);
  const page = await context.newPage();
  const wrong = new Set();
  const going = new Set();
  loading.set(page, going);
  page.on('request', (request) => going.add(request));
  for (const end of ['requestfinished', 'requestfailed']) page.on(end, (request) => going.delete(request));
  page.on('request', (request) => { if (!/^(data|blob):/.test(request.url()) && !request.url().startsWith(site.around)) wrong.add(`leaves the window: ${request.url()}`); });
  page.on('response', (response) => { if (response.status() >= 400) wrong.add(`${response.status()} ${response.url()}`); });
  page.on('pageerror', (e) => wrong.add(`error in the browser: ${e.message}`));
  page.on('console', (message) => { if (['error', 'warning'].includes(message.type())) wrong.add(`the browser says: ${message.text()}`); });
  // The time of the page goes as fast as the test wants.
  await page.clock.install();
  await page.goto(new URL(address, site.address).href);
  await page.locator(ready).first().waitFor();
  return { page, wrong, close: () => context.close() };
}

/** Everything that was asked for is there. */
async function settle(page) {
  const until = Date.now() + 5000;
  for (let quiet = 0; quiet < 3; quiet = loading.get(page).size ? 0 : quiet + 1) {
    if (Date.now() > until) throw new Error(`still loading: ${[...loading.get(page)].map((request) => request.url()).join(', ')}`);
    await page.waitForTimeout(30);
  }
  await page.clock.runFor(700);
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]'), undefined, { timeout: 5000 });
}
/** What the person would read of an error. A story may expect a refusal and takes it away before. */
const errorsOn = (page) => page.evaluate(() => [
  ...window.__WALLFACER_DEMO__.asked.map((name) => `nobody recorded ${name}`), ...window.__WALLFACER_DEMO__.left.map((name) => `would leave the window: ${name}`),
  ...[...document.querySelectorAll('[role="alert"], .toast--error, .error, .load-error')].filter((el) => el.offsetParent && el.textContent.trim()).map((el) => `an error is shown: ${el.textContent.trim().slice(0, 160)}`),
  ...(document.documentElement.scrollWidth > innerWidth ? ['the page is wider than the window'] : []),
]);

const faults = new Map();
const sizes = [];
const note = (what, view, wrong) => { for (const one of wrong) { const key = `${what}: ${one}`; faults.set(key, [...faults.get(key) ?? [], view]); } };
const nameOf = (address) => address.replace(/[^\w]+/g, '-').slice(1, 90) || 'start';

/** Goes through pages in one window, as a person does, which is much faster than a window for each. */
async function pages(view, addresses) {
  const window = await open(view, `?theme=${view.theme}#${addresses[0]}`);
  for (const address of addresses) {
    try {
      await window.page.evaluate(async (to) => { await document.querySelector('#app').__vue_app__.config.globalProperties.$router.push(to); }, address);
      await settle(window.page);
      if (shots) await window.page.screenshot({ path: `${shots}/${nameOf(address)} ${view.name}.png` });
      note(address, view.name, [...await errorsOn(window.page), ...window.wrong]);
    } catch (e) { note(address, view.name, [e.message.split('\n').slice(0, 3).join(' ')]); }
    window.wrong.clear();
    await window.page.evaluate(() => { for (const list of Object.values(window.__WALLFACER_DEMO__)) list.length = 0; });
  }
  await window.close();
}

/** What is no story begins on the board. */
const BEGINS_ON = { freely: 'story=automate' };

async function story(view, name) {
  const window = await open(view, `?${BEGINS_ON[name] ?? `story=${name}`}&theme=${view.theme}`);
  const { page } = window;
  const shoot = async (step) => { if (shots) await page.screenshot({ path: `${shots}/story-${name}-${step} ${view.name}.png` }); };
  try {
    await settle(page);
    await STORIES[name]({ page, shoot, settle: () => settle(page), pass: (seconds) => page.clock.runFor(seconds * 1000), phone: view.name === 'phone' });
    note(`story ${name}`, view.name, [...await errorsOn(page), ...window.wrong]);
  } catch (e) {
    await shoot('failed');
    note(`story ${name}`, view.name, [e.message.split('\n').slice(0, 5).join(' '), ...await errorsOn(page).catch(() => []), ...window.wrong]);
  }
  await window.close();
}

/** The page on which each story begins. */
const FIRST = { ask: 'ProjectPage', review: 'BoardPage', automate: 'BoardPage', release: 'ShippingPage' };

/**
 * What is loaded until a story can be used. The console then goes on to load its other pages, one
 * after the other, and stops when one of them does not come.
 */
async function size(name) {
  const page = await browser.newPage();
  const loaded = [];
  page.on('response', (response) => { loaded.push(response.body().then((body) => [response.url().split('/').at(-1), /\.(png|woff2)$/.test(response.url()) ? body.length : gzipSync(body).length], () => ['', 0])); });
  await page.route(/\/a\/\w+Page-[^/]+\.js$/, (route) => (route.request().url().includes(`/${FIRST[name]}-`) ? route.continue() : route.abort()));
  await page.goto(`${site.address}?story=${name}`);
  await page.locator('.app-main').first().waitFor();
  await page.waitForLoadState('networkidle');
  const files = (await Promise.all(loaded)).sort((a, b) => b[1] - a[1]);
  const kb = (some) => Math.round(some.reduce((sum, [, bytes]) => sum + bytes, 0) / 1000);
  sizes.push(`${name} ${kb(files)} KB`);
  if (kb(files) > MOST_KB) note(`story ${name}`, 'size', [`${kb(files)} KB are loaded before it can be used, more than ${MOST_KB}: ${files.slice(0, 5).map((file) => `${file[0]} ${kb([file])}`).join(', ')}`]);
  await page.close();
}

/** The page of the website around the demo opens a story, changes the theme and starts again. */
async function around(view) {
  const { page, wrong, close } = await open(view, site.around, 'iframe');
  const demo = page.frameLocator('iframe');
  const ready = (times) => page.waitForFunction((n) => window.heard.filter((m) => m.demo === 'ready').length === n, times, { timeout: 8000 });
  const say = (message) => page.evaluate((m) => window.say(m), message);
  try {
    await ready(1);
    await say({ demo: 'theme', theme: 'dark' });
    await demo.locator('html[data-theme="dark"]').waitFor({ timeout: 3000 });
    await say({ demo: 'open', story: 'review' });
    await ready(2);
    await demo.locator('.comment-form').waitFor({ timeout: 3000 });
    await demo.locator('html[data-theme="dark"]').waitFor({ timeout: 3000 });
    await demo.locator('.comment-form').getByRole('button', { name: 'Comment', exact: true }).click();
    await demo.locator('.comment-form').waitFor({ state: 'detached', timeout: 3000 });
    await say({ demo: 'again' });
    await ready(3);
    await demo.locator('.comment-form').waitFor({ timeout: 3000 });
  } catch (e) { wrong.add(e.message.split('\n').slice(0, 5).join(' ')); }
  note('the page around it', view.name, wrong);
  await close();
}

const PART = 14;
const all = [...PAGES, ...TASK_PAGES];
const parts = Array.from({ length: Math.ceil(all.length / PART) }, (_, i) => all.slice(i * PART, (i + 1) * PART));
const jobs = VIEWS.filter((view) => !wanted.length || wanted.includes(view.name)).flatMap((view) => [
  ...Object.keys(STORIES).filter((name) => !only.length || only.includes(name)).map((name) => () => story(view, name)),
  ...(view.name === 'light' && (!only.length || only.includes('around')) ? [() => around(view)] : []),
  ...(view.name === 'light' ? Object.keys(FIRST).filter((name) => !only.length || only.includes(name)).map((name) => () => size(name)) : []),
  ...(!only.length || only.includes('pages') ? parts.map((part) => () => pages(view, part)) : []),
]);
const began = Date.now();
await inParallel(jobs, AT_ONCE, (job) => job());
await browser.close();
site.close();
for (const [fault, views] of [...faults].sort()) console.log(`✗ ${fault} [${views.join('; ')}]`);
if (sizes.length) console.log(`Loaded until it can be used, compressed: ${sizes.sort().join(', ')}`);
console.log(`${jobs.length} windows in ${Math.round((Date.now() - began) / 1000)} s, ${faults.size ? `${faults.size} faults` : 'no fault'}`);
process.exit(faults.size ? 1 : 0);
