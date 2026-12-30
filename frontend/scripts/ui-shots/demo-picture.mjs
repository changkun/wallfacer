// Takes the pictures that the start page of the website shows until somebody starts the demo:
// the beginning of its first story, in the width of the page and in that of a phone, in each language.
//
//   node demo-picture.mjs --site <site/dist> --out <folder>
import { join } from 'node:path';
import { chromium } from 'playwright';
import { serve } from './demo-serve.mjs';
import { BROWSER, arg } from './scenes.mjs';

const FORMS = [{ form: 'wide', width: 1120, height: 700 }, { form: 'narrow', width: 390, height: 520 }];
const site = await serve(arg('site'));
const browser = await chromium.launch(BROWSER);
const LANGUAGES = [{ lang: 'en', suffix: '' }, { lang: 'zh', suffix: '-zh' }];
await Promise.all(LANGUAGES.flatMap(({ lang, suffix }) => FORMS.flatMap(({ form, width, height }) => ['light', 'dark'].map(async (theme) => {
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2, colorScheme: theme, reducedMotion: 'reduce' });
  await page.goto(`${site.demo}?story=ask&theme=${theme}&lang=${lang}`);
  await page.locator('.app-main').first().waitFor();
  await page.waitForLoadState('networkidle');
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]'));
  await page.evaluate(() => { document.activeElement?.blur(); });
  await page.screenshot({ path: join(arg('out'), `demo-${form}-${theme}${suffix}.png`) });
}))));
await browser.close();
site.close();
