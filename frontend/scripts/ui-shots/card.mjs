// Takes the picture that a shared link to the website shows, of site/card.html.
//
//   node card.mjs <folder of the website>
import { pathToFileURL } from 'node:url';
import { join, resolve } from 'node:path';
import { chromium } from 'playwright';
import { BROWSER } from './scenes.mjs';

const site = resolve(process.argv[2]);
const browser = await chromium.launch(BROWSER);
const page = await browser.newPage({ viewport: { width: 1200, height: 630 } });
await page.goto(pathToFileURL(join(site, 'card.html')).href);
await page.evaluate(() => document.fonts.ready);
await page.screenshot({ path: join(site, 'public/card.png') });
await browser.close();
