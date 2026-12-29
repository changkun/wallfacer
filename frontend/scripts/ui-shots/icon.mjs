// Makes the icons from the drawing of the mark and its colors: that of the app, on a square of
// ink, and for the tab of a light and of a dark browser the mark alone.
//
//   node icon.mjs <frontend folder>
import { readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { chromium } from 'playwright';

const frontend = resolve(process.argv[2]);
const read = (file) => readFileSync(join(frontend, 'src', file), 'utf8');
const mark = read('ui/brand.svg');

const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN });
async function icon(name, side, theme, body) {
  const page = await browser.newPage({ viewport: { width: side, height: side } });
  await page.setContent(`<html data-theme="${theme}"><style>${read('styles/tokens.css')}
    body { display: grid; place-items: center; width: ${side}px; height: ${side}px; margin: 0; background: none }
    svg { display: block }</style>${body}</html>`);
  await page.screenshot({ path: join(frontend, 'public/static', `${name}.png`), omitBackground: true });
  await page.close();
}

await icon('app-icon', 1024, 'light', `<style>
  main { display: grid; place-items: center; width: 100%; height: 100%; border-radius: 23%; background: var(--brand) }
  svg { width: 62% }</style><main><div data-theme="dark" style="display: contents">${mark}</div></main>`);
// A browser makes it 16 or 32 pixels large. The feet of the letter end on a whole one there.
for (const theme of ['light', 'dark']) await icon(`tab-${theme}`, 128, theme, `<style>svg { align-self: end; width: 100%; margin-bottom: 8px }</style>${mark}`);
await browser.close();
