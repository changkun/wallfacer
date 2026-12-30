// The short films: one for each function, by the names that site/src/text.ts uses. A film begins at a
// screen of the pictures (`scene`, see frontend/scripts/ui-shots/scenes.mjs), or at an address (`at`).
// story() is what the person does, and how long each thing rests.
import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { workspace } from './stage.mjs';

const WIDE = { width: 1280, height: 800 };
const PHONE = { width: 390, height: 760 };

/** What a story takes hold of. Of two pages that are there, the one on top is the last. */
function hands(page) {
  const main = page.locator('main').last();
  const the = (role) => (name, within = page) => within.getByRole(role, { name, exact: typeof name === 'string' }).filter({ visible: true }).first();
  return { main, button: the('button'), tab: the('tab'), link: the('link'), box: the('textbox'), option: the('option'), select: the('combobox'), toggle: the('switch'), radio: the('radio') };
}
const there = (locator) => async () => await locator.count() > 0;

/** The remote has a commit that is not here, and here is one that it does not have. */
async function apart() {
  const { folder } = await workspace();
  const git = (cwd, ...args) => execFileSync('git', ['-C', cwd, '-c', 'user.name=Bo Li', '-c', 'user.email=bo@example.com', ...args], { stdio: 'pipe' });
  const [remote, other] = [`${folder}.git`, `${folder}-bo`];
  const commit = (cwd, file, text, message) => { writeFileSync(join(cwd, file), text); git(cwd, 'add', file); git(cwd, 'commit', '-qm', message); };
  git(folder, 'init', '-q', '--bare', remote);
  git(folder, 'remote', 'add', 'origin', remote);
  git(folder, 'push', '-q', '-u', 'origin', 'main');
  git(folder, 'clone', '-q', '-b', 'main', remote, other);
  commit(other, 'docs/zones.md', '# Time zones\n\nAn entry keeps the zone in which it was started.\n', 'docs: say how time zones are kept');
  git(other, 'push', '-q');
  commit(folder, 'docs/backup.md', '# Copies\n\ntally keeps the last ten copies of your entries.\n', 'docs: say where the copies are');
  git(folder, 'fetch', '-q');
}

/** The terminal shows the folder only by its name. */
async function shortPrompt() {
  const { folder } = await workspace();
  writeFileSync(join(dirname(folder), 'home', '.bashrc'), "PS1='\\W $ '\n");
}

const CLIPS = {
  inbox: {
    scene: 'inbox',
    async story({ camera, page }) {
      const { main, box, button } = hands(page);
      await camera.wait(1);
      await camera.press(main.getByText('Shall I leave the running one out?').first());
      await camera.wait(1.2);
      await camera.press(box(/^(Message|Reply)/, main));
      await camera.type('Leave it out.');
      await camera.wait(0.3);
      await camera.press(button('Send', main));
      await camera.cut(there(main.getByText('Running', { exact: true })), 'the agent to go on');
      await camera.wait(2);
    },
  },
  board: {
    scene: 'board',
    async story({ camera, page }) {
      const { main, button, radio } = hands(page);
      await camera.wait(0.7);
      await camera.press(button('New task'));
      await camera.wait(0.4);
      await camera.type('Print the hours of today with `tally today`.');
      await camera.wait(0.4);
      await camera.press(button('Add'));
      const card = main.locator('.task-card').filter({ hasText: 'Hours of today' });
      await camera.cut(there(card), 'the title');
      await camera.wait(1);
      await camera.press(button('Start', card));
      await camera.wait(2);
      await camera.press(button('View'));
      await camera.wait(0.5);
      await camera.press(radio('List'));
      await camera.wait(0.4);
      await page.keyboard.press('Escape');
      await camera.wait(2);
    },
  },
  automation: {
    scene: 'board',
    async story({ camera, page }) {
      const { button, toggle } = hands(page);
      await camera.wait(0.8);
      await camera.press(button(/^Automation/));
      await camera.wait(0.6);
      await camera.press(toggle('Start'));
      await camera.wait(2.4);
    },
  },
  models: {
    scene: 'chat-model', closed: true,
    async story({ camera, page }) {
      const { button, option } = hands(page);
      await camera.wait(0.6);
      await camera.press(button(/^Model:/));
      await camera.wait(1);
      await camera.press(option(/Sonnet/));
      await camera.wait(1.8);
    },
  },
  review: {
    scene: 'task-review-debate', closed: true,
    async story({ camera, page }) {
      const { main } = hands(page);
      const finding = (line) => main.locator('summary').filter({ hasText: line });
      await camera.wait(1);
      await camera.press(finding('app.js:27'));
      await camera.wait(1.6);
      await camera.press(finding('app.js:31'));
      await camera.wait(2);
    },
  },
  preview: {
    scene: 'task-preview',
    async story({ camera, page }) {
      const { main, button } = hands(page);
      await camera.wait(1);
      await camera.press(button('Phone', main));
      await camera.wait(1.4);
      await camera.press(button('Before', main));
      await camera.wait(0.6);
      await camera.press(button('Start', main));
      await camera.cut(there(page.frameLocator('iframe').getByText('This week')), 'the page as it was');
      await camera.wait(2);
    },
  },
  sync: {
    at: '/shipping', prepare: apart,
    async story({ camera, page }) {
      const { button } = hands(page);
      await camera.wait(1.4);
      await camera.press(button(/^Sync/));
      await camera.wait(0.6);
      await camera.cut(async () => await page.getByRole('button', { name: /^Sync/ }).count() === 0, 'the end of the sync');
      await camera.wait(2);
    },
  },
  shipping: {
    scene: 'shipping',
    async story({ camera, page }) {
      const { button, main } = hands(page);
      await camera.wait(0.8);
      await camera.press(button(/of Export the week as CSV/, main));
      await camera.wait(1.8);
      await camera.press(button('Release…', main));
      await camera.wait(2.2);
    },
  },
  errors: {
    scene: 'production',
    async story({ camera, page }) {
      const { button, link } = hands(page);
      const main = () => page.locator('main').last();
      await camera.wait(1.6);
      await camera.press(button('Fix'));
      await camera.wait(1.4);
      await camera.press(button('Add'));
      await camera.wait(0.4);
      await camera.press(link(/^Board/));
      await camera.cut(there(main().getByText('Report without a week')), 'the title');
      await camera.wait(2);
    },
  },
  plan: {
    scene: 'plan',
    async story({ camera, page }) {
      const { button, radio, main } = hands(page);
      await camera.wait(1);
      await camera.scroll(main.getByRole('heading', { name: 'When both have changed something' }), 120);
      await camera.wait(1);
      await camera.press(button('View'));
      await camera.wait(0.5);
      await camera.press(radio('Map'));
      await camera.wait(0.4);
      await page.keyboard.press('Escape');
      await camera.wait(2.4);
    },
  },
  schedule: {
    scene: 'schedule-week',
    async story({ camera, page }) {
      const { main, tab } = hands(page);
      await camera.wait(0.8);
      await camera.press(main.getByRole('button', { name: /Talk to an accountant/ }).first());
      await camera.wait(2);
      await page.keyboard.press('Escape');
      await camera.wait(0.4);
      await camera.press(tab('Routines'));
      await camera.wait(1.8);
    },
  },
  notes: {
    scene: 'note',
    async story({ camera, page }) {
      const { main, button, tab } = hands(page);
      const made = main.getByText('Backlog', { exact: true });
      const before = await made.count();
      await camera.wait(1.2);
      await camera.press(button('Create task', main));
      await camera.cut(async () => await made.count() > before, 'the task');
      await camera.wait(1.4);
      await camera.press(tab('Transcript', main));
      await camera.wait(2);
    },
  },
  files: {
    scene: 'file-comments', plain: true,
    async story({ camera, page }) {
      const { button } = hands(page);
      await camera.wait(0.8);
      await camera.press(button('Comment on line 13'));
      await camera.wait(0.3);
      await camera.type('Let people choose how many.');
      await camera.wait(0.4);
      await camera.press(button('Comment'));
      await camera.wait(2);
    },
  },
  whiteboard: {
    scene: 'whiteboard',
    async story({ camera, page }) {
      const { button } = hands(page);
      await camera.wait(1);
      await camera.press(button('Tasks'));
      await camera.wait(1);
      await camera.press(button('Send'));
      await camera.wait(0.4);
      await camera.cut(there(page.getByText('Join the entries of two computers')), 'the tasks');
      await camera.wait(2.4);
    },
  },
  agents: {
    scene: 'workflow',
    async story({ camera, page }) {
      const { select, option } = hands(page);
      await camera.wait(1);
      await camera.press(page.locator('.step-row').filter({ hasText: 'Tester' }));
      await camera.wait(1);
      await camera.press(select('Order'));
      await camera.wait(0.5);
      await camera.press(option(/^Handoffs/));
      await camera.wait(1.8);
    },
  },
  search: {
    scene: 'board',
    async story({ camera, page }) {
      const { button } = hands(page);
      await camera.wait(0.6);
      await camera.press(button('Search and run commands'));
      await camera.wait(0.3);
      await camera.type('export');
      await camera.wait(1.4);
      await camera.press(page.getByRole('dialog').getByText('Export the week as CSV').first());
      await camera.wait(1.8);
    },
  },
  terminal: {
    scene: 'terminal', closed: true, prepare: shortPrompt,
    async story({ camera, page }) {
      const { button } = hands(page);
      await camera.wait(0.6);
      await camera.press(button('Terminal'));
      await camera.wait(0.8);
      await camera.type('go test ./...\n');
      await camera.cut(there(page.locator('.xterm').getByText(/internal\/report/)), 'the tests');
      await camera.wait(2);
    },
  },
  analytics: {
    scene: 'analytics',
    async story({ camera, page }) {
      const { main } = hands(page);
      await camera.wait(1.4);
      const details = main.locator('summary, button').filter({ hasText: 'Details' }).first();
      await camera.press(details);
      await camera.wait(0.6);
      await camera.scroll(details, 60);
      await camera.wait(1.8);
    },
  },
  mobile: {
    scene: 'inbox', view: PHONE,
    async story({ camera, page }) {
      const { main, link } = hands(page);
      await camera.wait(1);
      await camera.press(main.getByText('Export the week as CSV').first());
      await camera.wait(1.6);
      await camera.press(link(/^Inbox/));
      await camera.wait(0.8);
      await camera.press(link('Board'));
      await camera.wait(1.8);
    },
  },
};

/** Finds a short film and what its scene brings along. */
export function clip(name, scenes) {
  const it = CLIPS[name];
  if (!it) throw new Error(`there is no film ${name}`);
  const { at, before, open } = scenes[it.scene] ?? it;
  return { ...it, view: it.view ?? WIDE, phone: it.view === PHONE, at, before: it.plain ? undefined : before, open: it.closed ? undefined : open };
}
export const NAMES = Object.keys(CLIPS);
