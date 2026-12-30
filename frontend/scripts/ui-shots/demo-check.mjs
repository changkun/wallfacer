// Opens every page in the demo of the website and plays its four stories to their end, light,
// dark and as wide as a phone, and does what a visitor may do besides, also on the start page
// around it. The guide and the changelog are opened on a phone. It fails on something that nobody
// recorded, on a request that leaves the website, on what is wider than the window, and on an
// error in the browser or on the page.
//
//   node demo-check.mjs --site <site/dist> [--only start|pages|texts|ask|review|automate|release|freely] [--views 'light;phone'] [--shots <folder>]
import { mkdirSync, readdirSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { chromium } from 'playwright';
import { PAGES, TASK_PAGES } from './demo-pages.mjs';
import { serve } from './demo-serve.mjs';
import { STORIES } from './demo-stories.mjs';
import { inTheLanguage } from './language.mjs';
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

const site = await serve(arg('site'));
const browser = await chromium.launch(BROWSER);

/**
 * A diagram is shown in a frame in which no script may run. The clock of this check is one that is
 * put into every frame, so the browser sometimes says that it has kept it out.
 */
const KEPT_OUT = /^Blocked script execution in 'about:srcdoc'/;

/** What each window is still loading. `networkidle` would also wait for frames of a page that was left. */
const loading = new WeakMap();

/** A window with the demo, and what goes wrong in it. */
async function open({ width, height, theme }, address, ready = '.app-main') {
  const context = await browser.newContext({ viewport: { width, height }, colorScheme: theme, reducedMotion: 'reduce', timezoneId: 'Europe/Berlin' });
  // Under this name the website keeps the theme. A change in the frame would change the page around it.
  await context.addInitScript((chosen) => { if (window === top) localStorage.setItem('theme', chosen); }, theme);
  context.setDefaultTimeout(6000);
  const page = await context.newPage();
  const wrong = new Set();
  const going = new Set();
  loading.set(page, going);
  page.on('request', (request) => going.add(request));
  for (const end of ['requestfinished', 'requestfailed']) page.on(end, (request) => going.delete(request));
  page.on('request', (request) => { if (!/^(data|blob):/.test(request.url()) && !request.url().startsWith(site.website)) wrong.add(`leaves the window: ${request.url()}`); });
  page.on('response', (response) => { if (response.status() >= 400) wrong.add(`${response.status()} ${response.url()}`); });
  page.on('pageerror', (e) => wrong.add(`error in the browser: ${e.message}`));
  page.on('console', (message) => { if (['error', 'warning'].includes(message.type()) && !KEPT_OUT.test(message.text())) wrong.add(`the browser says: ${message.text()}`); });
  // The time of the page goes as fast as the test wants.
  await page.clock.install();
  await page.goto(new URL(address, site.demo).href);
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
  await page.goto(`${site.demo}?story=${name}`);
  await page.locator('.app-main').first().waitFor();
  await page.waitForLoadState('networkidle');
  const files = (await Promise.all(loaded)).sort((a, b) => b[1] - a[1]);
  const kb = (some) => Math.round(some.reduce((sum, [, bytes]) => sum + bytes, 0) / 1000);
  sizes.push(`${name} ${kb(files)} KB`);
  if (kb(files) > MOST_KB) note(`story ${name}`, 'size', [`${kb(files)} KB are loaded before it can be used, more than ${MOST_KB}: ${files.slice(0, 5).map((file) => `${file[0]} ${kb([file])}`).join(', ')}`]);
  await page.close();
}

/** The corners of the console, which the start page has too, and those that are round. */
const CORNERS = [4, 6, 8, 10, 12, 999];

/** The start page: somebody starts the demo there, changes the theme, begins again, opens another page and makes it as large as the window. */
async function start(view, path) {
  const { page, wrong, close } = await open(view, site.website + path, '[data-start]');
  if (path) inTheLanguage(page);
  const demo = page.frameLocator('.demo-page iframe');
  const phone = view.name === 'phone';
  const window = page.locator('.demo-window');
  const usable = () => page.locator('.is-open:not(.is-loading)').waitFor();
  const press = (what) => page.locator(what).filter({ visible: true }).first().click();
  const shoot = async (step) => { if (shots) await page.screenshot({ path: `${shots}/start${path.replace('/', '')}-${step} ${view.name}.png` }); };
  try {
    for (const fault of await page.evaluate((corners) => {
      const found = [];
      const seen = [...document.querySelectorAll('main *')].filter((el) => el.offsetParent);
      for (const el of seen) { const corner = parseFloat(getComputedStyle(el).borderTopLeftRadius); if (corner && !corners.includes(corner) && !el.matches('.switch, .switch *')) found.push(`a corner of ${corner}px: ${el.tagName} ${el.className}`); }
      const ends = new Set([...document.querySelectorAll('.top .wide, main > section, .bottom .wide')].map((el) => Math.round(el.getBoundingClientRect().right)));
      if (ends.size > 1) found.push(`its parts end at ${[...ends].join(', ')}px`);
      if (document.documentElement.scrollWidth > innerWidth) found.push('the page is wider than the window');
      return found;
    }, CORNERS)) wrong.add(fault);
    await shoot('1');
    await press('[data-start]');
    await usable();
    await demo.getByText('I forget to stop the timer').first().waitFor();
    await demo.locator(`html[lang="${await page.locator('html').getAttribute('lang')}"]`).waitFor({ state: 'attached' });
    if (phone) { await shoot('2'); await press('[data-back]'); await page.locator('.is-large').waitFor({ state: 'detached' }); }
    await press('[data-theme-button]');
    await demo.locator(`html[data-theme="${view.theme === 'dark' ? 'light' : 'dark'}"]`).waitFor({ state: 'attached' });
    await press('[data-story="review"]');
    await usable();
    const comment = demo.locator('.comment-form');
    if (!phone) {
      const before = await page.evaluate(() => scrollY);
      await comment.getByRole('button', { name: 'Comment', exact: true }).click();
      await comment.waitFor({ state: 'detached' });
      if (await page.evaluate(() => scrollY) !== before) wrong.add('the page moves with what is done in the console');
      await press('[data-again]');
      await usable();
      await comment.waitFor();
      await press('[data-large]');
    }
    const { width, height } = await window.boundingBox();
    if (width !== view.width || height !== view.height) wrong.add(`the large window has ${width} by ${height}px`);
    await shoot('3');
    // The way back of the browser leads to the page, and what was begun is still there.
    await page.goBack();
    if (!phone && !await comment.isVisible()) wrong.add('the way back takes away what was begun');
    await press('[data-at="/inbox"]');
    await usable();
    await demo.getByText('Ready to merge').first().waitFor();
    if (await page.locator('.demo-page iframe').count() !== 1) wrong.add('an earlier demo is still there');
    await shoot('4');
  } catch (e) { wrong.add(e.message.split('\n').slice(0, 5).join(' ')); await shoot('failed'); }
  note(`the start page /${path}`, view.name, wrong);
  await close();
}

/** Texts of the guide and the changelog, on a phone. */
async function texts(view, paths) {
  const { page, wrong, close } = await open(view, new URL(paths[0], site.website).href, 'main');
  for (const path of paths) {
    try {
      await page.goto(new URL(path, site.website).href);
      if (await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)) wrong.add(`/${path} is wider than the window`);
    } catch (e) { wrong.add(`/${path}: ${e.message.split('\n')[0]}`); }
  }
  note('the website', view.name, wrong);
  await close();
}

const PART = 14;
const inParts = (list) => Array.from({ length: Math.ceil(list.length / PART) }, (_, i) => list.slice(i * PART, (i + 1) * PART));
const parts = inParts([...PAGES, ...TASK_PAGES]);
const texted = inParts(readdirSync(arg('site'), { recursive: true }).filter((file) => /(docs|changelog)\/(.*\/)?index\.html$/.test(file)).map((file) => file.slice(0, -'index.html'.length)));
const jobs = VIEWS.filter((view) => !wanted.length || wanted.includes(view.name)).flatMap((view) => [
  ...Object.keys(STORIES).filter((name) => !only.length || only.includes(name)).map((name) => () => story(view, name)),
  ...(!only.length || only.includes('start') ? ['', 'zh/'].map((path) => () => start(view, path)) : []),
  ...(view.name === 'light' ? Object.keys(FIRST).filter((name) => !only.length || only.includes(name)).map((name) => () => size(name)) : []),
  ...(!only.length || only.includes('pages') ? parts.map((part) => () => pages(view, part)) : []),
  ...(view.name === 'phone' && (!only.length || only.includes('texts')) ? texted.map((part) => () => texts(view, part)) : []),
]);
const began = Date.now();
await inParallel(jobs, AT_ONCE, (job) => job());
await browser.close();
site.close();
for (const [fault, views] of [...faults].sort()) console.log(`✗ ${fault} [${views.join('; ')}]`);
if (sizes.length) console.log(`Loaded until it can be used, compressed: ${sizes.sort().join(', ')}`);
console.log(`${jobs.length} windows in ${Math.round((Date.now() - began) / 1000)} s, ${faults.size ? `${faults.size} faults` : 'no fault'}`);
process.exit(faults.size ? 1 : 0);
