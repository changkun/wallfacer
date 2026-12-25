// Makes an icon, a square of 1024 pixels with clear corners, from the drawing of the
// mark, with its light or its dark tile.
//
//   node icon.mjs brand.svg light|dark icon.png
import { readFileSync } from 'node:fs';
import { chromium } from 'playwright';

const [drawing, theme, out] = process.argv.slice(2);
const browser = await chromium.launch({ executablePath: process.env.SHELL_BIN });
const page = await browser.newPage({ viewport: { width: 1024, height: 1024 } });
await page.setContent(`<style>:root { color-scheme: ${theme} } body { margin: 0 } svg { display: block }</style>${readFileSync(drawing, 'utf8')}`);
await page.screenshot({ path: out, omitBackground: true });
await browser.close();
