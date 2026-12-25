// Takes a picture of the screens in scenes.mjs.
//
//   node snap.mjs --base http://localhost:8099 --out ./shots [--only board,plan]
//                 [--theme light|dark|both] [--width 1440] [--height 900]
//
// A picture in dark ends in -dark. Every picture has two pixels per point. It
// prints the errors that a page reported; the exit code is 1 when one did not
// come up.
import { mkdirSync } from 'node:fs';
import { chromium } from 'playwright';
import { arg, chosen, inParallel, visit } from './scenes.mjs';

const base = arg('base', process.env.BASE ?? 'http://localhost:8099');
const out = arg('out', './shots');
const theme = arg('theme', 'light');
const view = { width: Number(arg('width', 1440)), height: Number(arg('height', 900)), scale: 2 };

mkdirSync(out, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN });
const jobs = chosen().flatMap((name) => (theme === 'both' ? ['light', 'dark'] : [theme]).map((t) => ({ name, theme: t })));
let missing = 0;
await inParallel(jobs, 4, async (job) => {
  const file = `${out}/${job.name}${job.theme === 'dark' ? '-dark' : ''}.png`;
  try {
    const { page, errors, close } = await visit(browser, base, job.name, { ...view, theme: job.theme });
    await page.screenshot({ path: file });
    await close();
    console.log(file, errors.join(' | '));
  } catch (e) {
    missing++;
    console.log(`${file} not taken: ${e.message.split('\n')[0]}`);
  }
});
await browser.close();
process.exit(missing ? 1 : 0);
