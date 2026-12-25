// Makes the icon of the app, a square of 1024 pixels with clear corners, from the
// drawing of the mark.
//
//   node icon.mjs brand.svg icon.png
import { readFileSync } from 'node:fs';
import { chromium } from 'playwright';

const [drawing, out] = process.argv.slice(2);
const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN });
const page = await browser.newPage({ viewport: { width: 1024, height: 1024 } });
await page.setContent(`<style>body { margin: 0 } svg { display: block }</style>${readFileSync(drawing, 'utf8')}`);
await page.screenshot({ path: out, omitBackground: true });
await browser.close();
