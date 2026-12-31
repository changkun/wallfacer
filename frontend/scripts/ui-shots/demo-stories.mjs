// What a visitor does in the demo with their own hands, each from a page of the console. The time of
// the page is in the hands of the test: `pass` lets seconds go by, and an agent is done in a moment.

import { TASK } from './ids.mjs';

const button = (at, name) => at.getByRole('button', { name, exact: typeof name === 'string' }).filter({ visible: true }).first();
const inBoard = (page, column) => page.locator('.board').getByRole('region', { name: column });

const go = (page, to) => page.evaluate(async (at) => { await document.querySelector('#app').__vue_app__.config.globalProperties.$router.push(at); }, to);

async function seen(locator, what) {
  await locator.waitFor({ timeout: 3000 }).catch(() => { throw new Error(`it does not get to: ${what}`); });
}
/** Lets time go by until something is there, at most so many seconds. */
async function until(locator, pass, seconds, what) {
  for (let gone = 0; gone < seconds && !await locator.isVisible(); gone++) await pass(1);
  await seen(locator, what);
}

/** Where each begins. */
export const FROM = { ask: '/projects/first?chat=new', automate: '/board', release: '/shipping', freely: '/board' };

export const STORIES = {
  async ask({ page, pass, shoot, settle, phone }) {
    await page.locator('.composer').getByRole('textbox').first().fill('An agent worked all night and nobody noticed. What could agentlog do about that?');
    await button(page, /^Send/).click();
    await pass(4);
    await shoot('1-answering');
    await until(button(page, 'Start'), pass, 20, 'a proposed task that can be started');
    await shoot('2-proposal');
    await button(page, 'Start').click();
    await settle();
    await pass(3);
    await shoot('3-started');
    await page.locator('a, button').filter({ hasText: 'Warn when an agent runs for a long time' }).first().click();
    await settle();
    await shoot('4-its-task');
    await until(button(phone ? page : page.locator('.open-task'), 'Merge'), pass, 30, 'the finished task');
    await settle();
    await shoot('5-finished');
  },

  async automate({ page, pass, shoot, settle, phone }) {
    if (phone) {
      await button(page, /^More/).click();
      await page.getByRole('menuitem', { name: /^Automation/ }).click();
    } else await button(page, /^Automation/).click();
    const panel = page.getByRole('dialog', { name: 'Automation' });
    await panel.getByRole('switch', { name: 'Start' }).click();
    await panel.getByRole('switch', { name: 'Merge' }).click();
    await settle();
    await shoot('1-switches');
    await page.keyboard.press('Escape');
    await pass(6);
    await shoot('2-works');
    const done = inBoard(page, 'Done');
    if (phone) await done.locator('[aria-expanded="false"]').first().click();
    // The last of them could only begin when the one before it was merged.
    for (const title of ['Read entries from a CSV file', 'Sign out and forget the token', 'Sign in on the page']) await until(done.getByText(title, { exact: true }).first(), pass, 60, `"${title}" is done`);
    await settle();
    await shoot('3-done');
  },

  async release({ page, pass, shoot, settle }) {
    await button(page, 'Merge').click();
    const sure = page.getByRole('dialog').or(page.getByRole('alertdialog')).filter({ visible: true }).first();
    await seen(sure, 'the question before the merge');
    await shoot('1-question');
    await button(sure, 'Merge').click();
    await settle();
    await shoot('2-merged');
    await button(page, /^Release/).click();
    await settle();
    await seen(sure.getByText('List the entries of one project').last(), 'the merged change in the notes');
    await shoot('3-version');
    await button(sure, /^Release v/).click();
    await pass(3);
    await settle();
    const version = page.locator('.release').first();
    await seen(version.getByRole('img', { name: '0 of 1 workflow finished' }), 'the work of GitHub on the release');
    await shoot('4-released');
    await until(version.getByRole('img', { name: 'release passed' }), pass, 65, 'the end of that work');
    await shoot('5-out');
  },

  /** A task of one's own, a turn that is ended, a task that has failed, and something that the demo does not do. */
  async freely({ page, pass, shoot, settle, phone }) {
    const main = phone ? page : page.locator('.open-task');
    await button(page, 'New task').click();
    const dialog = page.getByRole('dialog').filter({ visible: true }).first();
    await dialog.getByRole('textbox').first().fill('Print the week on paper');
    await shoot('1-own');
    await button(dialog, /^(Start|Add)/).click();
    await settle();
    await shoot('2-added');
    await go(page, `/board?task=${TASK.tags}`);
    await settle();
    await button(main, 'Resume').click();
    await until(button(main, 'Merge'), pass, 30, 'the repaired task');
    await shoot('3-resumed');
    await go(page, `/board?task=${TASK.running}`);
    await settle();
    if (phone) await button(page, 'Fix all').click();
    else await button(main, 'Resume').click();
    await until(button(main, 'Merge'), pass, 30, 'the work without its problems');
    await settle();
    await shoot('7-repaired');
    await go(page, `/board?task=${TASK.signOut}`);
    await settle();
    if (phone) await button(page, /^More/).click();
    await (phone ? page.getByRole('menuitem', { name: 'Stop' }) : button(main, 'Stop')).click();
    await pass(1);
    await shoot('4-stopped');
    await button(main, 'Resume').click();
    await until(main.getByText('tells the identity server').filter({ visible: true }).first(), pass, 30, 'the end of the turn that was stopped');
    await go(page, '/settings?tab=workspace');
    await settle();
    await page.getByRole('textbox', { name: 'Name' }).fill('Latere 2');
    await page.keyboard.press('Tab');
    await pass(1);
    await seen(page.getByText('The demo cannot do this. Install Wallfacer to try it.').first(), 'the refusal');
    await shoot('5-refused');
    await page.locator('.toaster').getByRole('button', { name: 'Dismiss' }).click();
    await page.locator('.toast').waitFor({ state: 'detached' });
  },
};
