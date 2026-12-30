// Opens the page of the console with which a recording begins, and holds its
// clock. demo.sh runs the console and names it in $BASE.
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { Camera, FPS } from './camera.mjs';

const base = process.env.BASE;

export const option = (name, otherwise) => (process.argv.includes(`--${name}`) ? process.argv[process.argv.indexOf(`--${name}`) + 1] : otherwise);

/** Asks the server as the console does. */
export async function ask(method, path, body) {
  const key = /"serverApiKey":"([^"]*)"/.exec(await (await fetch(base)).text())?.[1];
  const answer = await fetch(base + path, { method, headers: { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
  if (!answer.ok) throw new Error(`${method} ${path} answered ${answer.status}: ${await answer.text()}`);
  return answer.status === 204 ? undefined : answer.json();
}

/** The workspace of the demo, with the address below which its own things are. */
export async function workspace() {
  const { workspaces: [it] } = await ask('GET', '/api/workspaces');
  return { ...it, folder: it.folders[0], here: `/api/o/${it.org}/w/${it.id}` };
}

/**
 * Records story(film) into <out>/<name>.mkv, without loss, and returns its
 * size, its length and when each of its parts begins, in seconds. The poster is
 * its first picture, unless the story takes another one. A page that reports a
 * fault stops the recording, but for a request that `may` fail.
 */
export async function record({ name, out, phone, dark, view, at, before, open, start = { x: 0.55, y: 0.7 }, may = () => false }, story) {
  // demo.sh starts a recording in the folder that holds Playwright.
  const { chromium } = createRequire(join(process.cwd(), 'here.js'))('playwright');
  // On Linux it would move each letter to a whole pixel, which nobody sees on a screen of today.
  const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN, args: ['--font-render-hinting=none'] });
  const context = await browser.newContext({
    viewport: view, deviceScaleFactor: Number(process.env.SCALE ?? 2), colorScheme: dark ? 'dark' : 'light', isMobile: phone, hasTouch: phone,
  });
  await context.addInitScript((t) => { if (window === top) localStorage.setItem('wallfacer-theme', t); }, dark ? 'dark' : 'light');
  await context.addInitScript(() => Object.defineProperty(Notification, 'permission', { get: () => 'granted' }));
  const from = { x: view.width * start.x, y: view.height * start.y };
  const camera = await Camera.open(context, { phone, start: from, master: join(out, `${name}.mkv`) });
  const { page } = camera;
  const faults = [];
  page.on('pageerror', (e) => faults.push(e.message));
  page.on('response', (r) => { if (r.status() >= 400 && !may(r)) faults.push(`${r.request().method()} ${r.url()} answered ${r.status()}`); });

  try {
    await before?.(page);
    await page.goto(base + at);
    await page.locator('.app-main').first().waitFor();
    await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]'));
    await open?.(page);
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(1500);
    if (!phone) await page.mouse.move(from.x, from.y);
    await camera.hold();
    const poster = join(out, `${name}.png`);
    await camera.still(poster);
    await story({ camera, page, phone, from, poster });
  } catch (e) {
    await page.screenshot({ path: join(out, `${name}-stopped.png`) }).catch(() => {});
    const there = await page.locator('button, a[href], [role="menuitem"], [role="tab"], summary').evaluateAll((all) => all.filter((el) => el.checkVisibility())
      .map((el) => el.getAttribute('aria-label') ?? el.innerText.trim().replace(/\s+/g, ' ').slice(0, 60)));
    throw new Error(`${name} stopped: ${e.message}\nThe page has: ${there.join(' | ')}`, { cause: e });
  } finally {
    await camera.close();
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await browser.close();
  }
  if (faults.length) throw new Error(`something went wrong in the page of ${name}:\n${faults.join('\n')}`);
  return { ...view, seconds: Math.round((camera.frames / FPS) * 100) / 100, parts: Object.fromEntries(camera.marks.map((m) => [m.name, m.start])) };
}
