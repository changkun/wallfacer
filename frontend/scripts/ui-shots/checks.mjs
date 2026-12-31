// Opens every screen of the console in a browser, in three widths and both
// themes, and checks what only a browser can tell: that nothing breaks while a
// screen is drawn, that its controls can be reached and its text be read.
//
//   node checks.mjs --base http://localhost:8099 [--only board,plan] [--views 'desktop;phone'] [--shots <dir>]
//
// --shots writes a picture of each screen that has a fault. The exit code is 1
// when something is wrong. A run that is stopped tells what it has found until then.
import { mkdirSync } from 'node:fs';
import { chromium } from 'playwright';
import { inspect } from './inspect.mjs';
import { OWN_TYPE } from './ownType.mjs';
import { BROWSER, SCENES, arg, chosen, inParallel, visit } from './scenes.mjs';

const base = arg('base', process.env.BASE ?? 'http://localhost:8099');
const shots = arg('shots', '');
const AT_ONCE = 6;

const VIEWS = [
  { name: 'desktop', width: 1440, height: 900 },
  { name: 'desktop, dark', width: 1440, height: 900, theme: 'dark' },
  { name: 'tablet', width: 1024, height: 768 },
  { name: 'phone', width: 390, height: 780 },
];
const PHONE = VIEWS.at(-1);
const wanted = arg('views', '').split(';').filter(Boolean);
const fits = (scene, view) => !(scene.wide && view === PHONE) && !(scene.narrow && view !== PHONE);

if (shots) mkdirSync(shots, { recursive: true });
const browser = await chromium.launch(BROWSER);
const faults = new Map();
const jobs = chosen().flatMap((name) => VIEWS.filter((v) => (!wanted.length || wanted.includes(v.name)) && fits(SCENES[name], v)).map((view) => ({ name, view })));
let seen = 0;
// What a scene answers in place of the server can break while another screen is looked at.
process.on('unhandledRejection', (e) => faults.set(`a scene broke: ${String(e.stack).split('\n').slice(0, 4).join(' ')}`, []));
process.once('SIGTERM', () => { tell(`stopped after ${seen} of ${jobs.length} screens`); process.exit(1); });
await inParallel(jobs, AT_ONCE, async ({ name, view }) => {
  let wrong;
  let open;
  try {
    open = await visit(browser, base, name, view);
    wrong = [...new Set([...await open.page.evaluate(inspect, { foreign: SCENES[name].foreign, ownType: OWN_TYPE }), ...open.errors.map((e) => `error on the page: ${e}`)])];
    if (wrong.length && shots) await open.page.screenshot({ path: `${shots}/${name} ${view.name}.png` });
  } catch (e) {
    wrong = [`the screen did not come up: ${e.message.split('\n').slice(0, 4).join(' ')}`];
  }
  await open?.close();
  seen++;
  // The same fault in several views is told once.
  for (const w of wrong) {
    const key = `${name}: ${w}`;
    faults.set(key, [...(faults.get(key) ?? []), view.name]);
  }
});
await browser.close();
tell(faults.size ? `${faults.size} faults on ${jobs.length} screens` : `${jobs.length} screens, no fault`);
process.exit(faults.size ? 1 : 0);

function tell(end) {
  for (const [fault, views] of [...faults].sort()) console.log(`✗ ${fault} [${views.length === VIEWS.length ? 'every view' : views.join('; ')}]`);
  console.log(end);
}
