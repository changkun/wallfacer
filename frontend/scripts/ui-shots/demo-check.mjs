// Opens every page in the demo of the website, light, dark and as wide as a phone, plays its films
// to their end in both languages, and does what a visitor may do, also on the start page around it. The guide and the changelog are opened in windows of several widths. It fails on something that nobody
// recorded, on a request that leaves the website, on what is wider than the window, and on an
// error in the browser or on the page.
//
//   node demo-check.mjs --site <site/dist> [--only start|pages|texts|films|ask|automate|release|freely] [--views 'light;phone'] [--shots <folder>]
import { mkdirSync, readFileSync, readdirSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { chromium } from 'playwright';
import { PAGES, TASK_PAGES } from './demo-pages.mjs';
import { serve } from './demo-serve.mjs';
import { FROM, STORIES } from './demo-stories.mjs';
import { BROWSER, arg, inParallel } from './scenes.mjs';

const VIEWS = [
  { name: 'light', width: 1280, height: 800, theme: 'light' },
  { name: 'dark', width: 1280, height: 800, theme: 'dark' },
  { name: 'phone', width: 390, height: 780, theme: 'light' },
];
const AT_ONCE = 6;
/** What a visitor loads at most until a film begins, compressed as a web server does it. */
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
async function open({ width, height, theme, time }, address, ready = '.app-main', reducedMotion = 'reduce') {
  const context = await browser.newContext({ viewport: { width, height }, colorScheme: theme, reducedMotion, timezoneId: 'Europe/Berlin' });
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
  await page.clock.install(time && { time });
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
/** What the person would read of an error. A visitor may expect a refusal and takes it away before. */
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

async function story(view, name) {
  const window = await open(view, `?theme=${view.theme}#${FROM[name]}`);
  const { page } = window;
  const shoot = async (step) => { if (shots) await page.screenshot({ path: `${shots}/${name}-${step} ${view.name}.png` }); };
  try {
    await settle(page);
    await STORIES[name]({ page, shoot, settle: () => settle(page), pass: (seconds) => page.clock.runFor(seconds * 1000), phone: view.name === 'phone' });
    note(name, view.name, [...await errorsOn(page), ...window.wrong]);
  } catch (e) {
    await shoot('failed');
    note(name, view.name, [e.message.split('\n').slice(0, 5).join(' '), ...await errorsOn(page).catch(() => []), ...window.wrong]);
  }
  await window.close();
}

/** The films, in the order of the start page. That of the phone is shown in the width of one, and the others are as wide as the window. */
const STEPS = new Map();
for (const [, name] of readFileSync(`${arg('site')}/index.html`, 'utf8').matchAll(/<li[^>]* data-film="(\w+)"/g)) STEPS.set(name, (STEPS.get(name) ?? 0) + 1);
const FILMS = [...STEPS.keys()];
/** How long the longest film may take. */
const LONGEST_S = 120;

/** The films that show a week, and days on which to play them as well: in its middle, and its last one. */
const ON_DAYS = { schedule: ['2027-03-03', '2027-03-06'] };

/** Plays a film in a frame, as the start page does. It says itself which control it does not find. */
async function film(name, lang, phone, day) {
  const size = phone ? { width: 390, height: 640 } : { width: 1240, height: 720 };
  const form = `${lang}${phone ? ', phone' : ''}${day ? `, ${day}` : ''}`;
  const { page, wrong, close } = await open({ ...size, theme: 'light', time: day && `${day}T10:00:00+01:00` }, `${site.website}empty`, 'body', 'no-preference');
  try {
    await page.evaluate((address) => {
      window.said = [];
      addEventListener('message', ({ data }) => window.said.push(data));
      document.body.innerHTML = `<iframe src="${address}" style="position:fixed;inset:0;width:100%;height:100%;border:0" inert></iframe>`;
    }, `${site.demo}?film=${name}&lang=${lang}&theme=light`);
    await page.waitForFunction(() => window.said.length);
    const over = () => page.evaluate(() => window.said.find((one) => one.demo === 'over'));
    let end;
    // What is asked of the stand-in is answered between two steps of the clock.
    for (let gone = 0; gone < LONGEST_S && !end; gone += 0.4) { await page.clock.runFor(400); end = await over(); }
    if (shots) await page.screenshot({ path: `${shots}/film-${name} ${form}.png` });
    if (!end) wrong.add('it does not end');
    if (end?.missed) wrong.add(end.missed);
    const [announced, played] = [await page.evaluate(() => window.said.filter((one) => one.demo === 'part').length), await page.evaluate(() => document.querySelector('iframe').contentWindow.__WALLFACER_DEMO__)];
    if (announced !== STEPS.get(name)) wrong.add(`it has ${announced} parts, and the page describes ${STEPS.get(name)}`);
    for (const one of [...played.asked, ...played.left]) wrong.add(`nobody recorded ${one}`);
  } catch (e) { wrong.add(e.message.split('\n').slice(0, 3).join(' ')); }
  note(`film ${name}`, form, wrong);
  await close();
}

/** The page on which a film begins that is played first, and one on the board. */
const FIRST = { ship: 'ProjectPage', board: 'BoardPage' };

/**
 * What is loaded until a film begins. The console then goes on to load its other pages, one
 * after the other, and stops when one of them does not come.
 */
async function size(name) {
  const page = await browser.newPage();
  const loaded = [];
  page.on('response', (response) => { loaded.push(response.body().then((body) => [response.url().split('/').at(-1), /\.(png|woff2)$/.test(response.url()) ? body.length : gzipSync(body).length], () => ['', 0])); });
  // EmptyPage is no page but what several of them have in common.
  await page.route(/\/a\/(?!Empty)\w+Page-[^/]+\.js$/, (route) => (route.request().url().includes(`/${FIRST[name]}-`) ? route.continue() : route.abort()));
  await page.goto(`${site.demo}?film=${name}&held`);
  await page.locator('.app-main').first().waitFor();
  await page.waitForLoadState('networkidle');
  const files = (await Promise.all(loaded)).sort((a, b) => b[1] - a[1]);
  const kb = (some) => Math.round(some.reduce((sum, [, bytes]) => sum + bytes, 0) / 1000);
  sizes.push(`${name} ${kb(files)} KB`);
  if (kb(files) > MOST_KB) note(`film ${name}`, 'size', [`${kb(files)} KB are loaded before it begins, more than ${MOST_KB}: ${files.slice(0, 5).map((file) => `${file[0]} ${kb([file])}`).join(', ')}`]);
  await page.close();
}

/** The corners of the console, which the start page has too, and those that are round. On a phone what holds something is rounder. */
const CORNERS = [4, 6, 8, 10, 12, 999];
const ON_PHONE = [18, 22];

/** The start page: the films play by themselves, one after the other, until somebody uses the console. */
async function start(view, path) {
  const { page, wrong, close } = await open(view, site.website + path, '.demo.is-open', 'no-preference');
  const demo = page.frameLocator('.demo-page iframe:not(.is-coming)');
  const phone = view.name === 'phone';
  const press = (what) => page.locator(what).filter({ visible: true }).first().click();
  const shoot = async (step) => { if (shots) await page.screenshot({ path: `${shots}/start${path.replace('/', '')}-${step} ${view.name}.png` }); };
  const plays = () => page.locator('[data-film][aria-current]').first().getAttribute('data-film');
  const pass = (seconds) => page.clock.runFor(seconds * 1000);
  /** The film that is asked for is in the window, and no other. */
  const shown = async (name) => {
    await page.locator(`[data-steps]:not([hidden]) [data-film="${name}"][aria-current]`).first().waitFor();
    if (await page.locator('[data-case][aria-selected="true"], [data-case][aria-pressed="true"]').count() !== 1) wrong.add('it is not said which case is shown');
    await page.locator(`.demo-page iframe[src*="film=${name}&"]:not(.is-coming)`).waitFor();
    if (await page.locator('.demo-page iframe:not(.is-coming)').count() !== 1) wrong.add('an earlier film is still there');
  };
  try {
    for (const fault of await page.evaluate((corners) => {
      const found = [];
      const seen = [...document.querySelectorAll('main *')].filter((el) => el.offsetParent);
      for (const el of seen) { const corner = parseFloat(getComputedStyle(el).borderTopLeftRadius); if (corner && !corners.includes(corner) && !el.matches('.switch, .switch *')) found.push(`a corner of ${corner}px: ${el.tagName} ${el.className}`); }
      const ends = new Set([...document.querySelectorAll('.top .wide, main > section:not(.demo), .bottom .wide')].map((el) => Math.round(el.getBoundingClientRect().right)));
      if (ends.size > 1) found.push(`its parts end at ${[...ends].join(', ')}px`);
      const [title, text] = ['.hero h1', '.hero .lead'].map((what) => document.querySelector(what).getBoundingClientRect());
      if (text.left > title.right && Math.abs(text.top - title.top) > 4) found.push('the title is not as high as the text beside it');
      if (document.documentElement.scrollWidth > innerWidth) found.push('the page is wider than the window');
      return found;
    }, phone ? [...CORNERS, ...ON_PHONE] : CORNERS)) wrong.add(fault);
    await page.locator('.demo').scrollIntoViewIfNeeded();
    await shown('ship');
    for (let gone = 0; gone < 20 && !await demo.getByText(path ? '昨晚有个 agent 跑了一整夜' : 'An agent worked all night').first().isVisible(); gone++) await pass(0.5);
    await demo.getByText(path ? '昨晚有个 agent 跑了一整夜' : 'An agent worked all night').first().waitFor();
    await shoot('1');
    await demo.locator(`html[lang="${await page.locator('html').getAttribute('lang')}"]`).waitFor({ state: 'attached' });
    await press('[data-theme-button]');
    await demo.locator(`html[data-theme="${view.theme === 'dark' ? 'light' : 'dark'}"]`).waitFor({ state: 'attached' });
    // One that is chosen comes at once, and after its end the next one.
    await press(`[data-case="${await page.locator('[data-steps]', { has: page.locator('[data-film="terminal"]') }).getAttribute('data-steps')}"]`);
    await press('[data-film="terminal"] button');
    await shown('terminal');
    for (let gone = 0; gone < 60 && await plays() === 'terminal'; gone++) { await pass(0.5); await page.waitForTimeout(10); }
    await shown('usage');
    await shoot('2');
    // Nothing goes on while it is paused.
    await page.locator('.demo-window').hover();
    await press('[data-play]');
    await pass(40);
    if (await plays() !== 'usage') wrong.add('a film that is paused goes on');
    // Whoever presses the window has the console, and the page around it stays where it is.
    const before = await page.evaluate(() => { document.querySelector('.demo-window').scrollIntoView({ block: 'center', behavior: 'instant' }); return scrollY; });
    await press('[data-use]');
    if (phone) await demo.locator('.topbar__back, .topbar__over').first().click();
    else await demo.locator('.app-rail').getByRole('link', { name: path ? '看板' : 'Board' }).first().click();
    await (phone ? demo.getByRole('link', { name: path ? '用量' : 'Usage' }) : demo.locator('.board')).first().waitFor();
    const after = await page.evaluate(() => scrollY);
    if (after !== before) wrong.add(`the page moves by ${after - before}px with what is done in the console`);
    if (!phone) await press('[data-large]');
    const { width, height } = await page.locator('.demo-window').boundingBox();
    if (width !== view.width || height !== view.height) wrong.add(`the large window has ${width} by ${height}px`);
    await shoot('3');
    // The way back of the browser leads to the page. On a phone the films then go on, and elsewhere the console is still there.
    await page.goBack();
    await page.locator('.is-large').waitFor({ state: 'detached' });
    if (!phone && !await demo.locator('.board').first().isVisible()) wrong.add('the way back takes away what was done');
    if (!phone) await press('[data-play]');
    await shown('usage');
    await page.locator('.is-used').waitFor({ state: 'detached' });
    await shoot('4');
  } catch (e) { wrong.add(e.message.split('\n').slice(0, 5).join(' ')); await shoot('failed'); }
  note(`the start page /${path}`, view.name, wrong);
  await close();
}

/** Who wants no movement sees a picture, and the films begin when they are asked for. */
async function still(view) {
  const { page, wrong, close } = await open(view, site.website, '.demo');
  try {
    await page.locator('.demo').scrollIntoViewIfNeeded();
    await page.waitForTimeout(300);
    if (await page.locator('.demo-page iframe').count()) wrong.add('it plays by itself');
    if (!await page.locator('.demo-page img').filter({ visible: true }).count()) wrong.add('it shows no picture');
    await page.locator('[data-play]').click();
    await page.locator('.demo.is-open').waitFor();
  } catch (e) { wrong.add(e.message.split('\n').slice(0, 5).join(' ')); }
  note('the start page without movement', view.name, wrong);
  await close();
}

/** One width for each way in which the guide and the changelog are laid out, the phone first. */
const WIDTHS = [390, 720, 1000, 1280];
/** Texts of the guide and the changelog. The text has most of the page, and nothing in it stands out of its line. */
async function texts(view, paths) {
  const { page, wrong, close } = await open(view, new URL(paths[0], site.website).href, 'main');
  for (const path of paths) {
    try {
      await page.goto(new URL(path, site.website).href);
      for (const width of WIDTHS) {
        await page.setViewportSize({ width, height: view.height });
        for (const problem of await page.evaluate(() => {
          const [doc, text] = [document.querySelector('.doc'), document.querySelector('.prose')];
          const out = [...text.querySelectorAll('p, li')].find((el) => el.scrollWidth > el.clientWidth + 1 && !el.closest('.table, pre'));
          return [
            document.documentElement.scrollWidth > innerWidth && 'is wider than the window',
            text.clientWidth < doc.clientWidth / 2 && 'gives its text less than half of the page',
            out && `has words that stand out of their line: ${out.textContent.trim().slice(0, 60)}`,
          ].filter(Boolean);
        })) wrong.add(`/${path} ${problem} at ${width}px`);
      }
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
  ...(!only.length || only.includes('start') ? [...['', 'zh/'].map((path) => () => start(view, path)), () => still(view)] : []),
  ...(view.name === 'light' ? Object.keys(FIRST).filter((name) => !only.length || only.includes(name)).map((name) => () => size(name)) : []),
  ...(!only.length || only.includes('pages') ? parts.map((part) => () => pages(view, part)) : []),
  ...(view.name === 'phone' && (!only.length || only.includes('texts')) ? texted.map((part) => () => texts(view, part)) : []),
]);
if (!only.length || only.includes('films') || FILMS.some((name) => only.includes(name))) for (const name of FILMS.filter((name) => !only.length || only.includes('films') || only.includes(name))) for (const phone of [false, true]) {
  if (phone || name !== 'phone') for (const lang of ['en', 'zh']) jobs.push(() => film(name, lang, phone));
  for (const day of ON_DAYS[name] ?? []) jobs.push(() => film(name, 'en', phone, day));
}
const began = Date.now();
await inParallel(jobs, AT_ONCE, (job) => job());
await browser.close();
site.close();
for (const [fault, views] of [...faults].sort()) console.log(`✗ ${fault} [${views.join('; ')}]`);
if (sizes.length) console.log(`Loaded until it can be used, compressed: ${sizes.sort().join(', ')}`);
console.log(`${jobs.length} windows in ${Math.round((Date.now() - began) / 1000)} s, ${faults.size ? `${faults.size} faults` : 'no fault'}`);
process.exit(faults.size ? 1 : 0);
