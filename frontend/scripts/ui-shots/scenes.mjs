// The screens of the console: where each one is and what brings it up. The
// pictures (snap.mjs) and the checks (checks.mjs) use the same list. Controls
// are found by the names a person sees.
const button = (page, name, options = {}) => page.getByRole('button', { name, exact: typeof name === 'string', ...options });
const press = (name) => (page) => button(page, name).first().click();
const choose = (list, name) => async (page) => {
  await page.getByLabel(list, { exact: true }).last().click();
  await page.getByRole('option', { name }).click();
};
const node = (name) => (page) => page.locator(`svg [aria-label^="${name}"]`).first().click();
const keys = (...all) => async (page) => { for (const k of all) await page.keyboard.press(k); };
const steps = (...all) => async (page) => { for (const s of all) await s(page); };

// The tasks that seed.mjs writes.
const OAUTH = '11111111-1111-4111-8111-111111111111';
const WAITING = '44444444-4444-4444-8444-444444444444';
const FAILED = '55555555-5555-4555-8555-555555555555';
const BACKLOG = '66666666-6666-4666-8666-666666666666';
const task = (id, tab) => `/board?task=${id}${tab ? `&tab=${tab}` : ''}`;
const SPEC = 'specs/shared/console-redesign.md';

export const SCENES = {
  board: { at: '/board' },
  'board-files': { at: '/board', open: press('Files') },
  'new-task': { at: '/board', open: steps(keys('n'), press(/^More options/)) },
  trash: { at: '/board', open: press('Trash') },
  automation: { at: '/board', open: press(/^Automation/) },
  'task-detail': { at: task(OAUTH) },
  'task-activity': { at: task(OAUTH, 'activity') },
  'task-changes': { at: task(OAUTH, 'changes') },
  'task-verification': { at: task(OAUTH, 'verification') },
  'task-history': { at: task(OAUTH, 'events') },
  'task-timeline': { at: task(OAUTH, 'timeline') },
  'task-waiting': { at: task(WAITING) },
  'task-failed': { at: task(FAILED) },
  'task-backlog': { at: task(BACKLOG) },

  chat: { at: '/chat' },
  plan: { at: `/plan?spec=${SPEC}` },
  whiteboard: { at: '/whiteboard', settle: 1500, foreign: '.excalidraw' },
  artifacts: { at: '/artifacts' },
  agents: { at: '/agent-graph' },
  'agent-built-in': { at: '/agent-graph', open: press(/^Commit message/) },
  'agent-new': { at: '/agent-graph', open: press('New agent') },
  'fleet-new': { at: '/agent-graph', open: press('New fleet') },
  'fleet-edit': { at: '/agent-graph', open: press('Make a copy') },
  'fleet-hands-on': { at: '/agent-graph', open: steps(press('Make a copy'), choose('How the agents share the work', /^Every agent/)) },
  'fleet-gone': { at: '/agent-graph?fleet=gone' },
  routines: { at: '/routines' },
  'routine-new': { at: '/routines', open: steps(press('New routine'), press(/^More options/)) },
  'routine-edit': { at: '/routines', open: press(/^Edit “/) },
  mission: { at: '/mission' },
  'mission-task': { at: '/mission', open: node('Task “Wire') },
  'mission-routine': { at: '/mission', open: node('Routine “') },
  'mission-spec': { at: '/mission', open: node('Spec “Platform-Native') },
  'mission-spec-text': { at: '/mission', open: steps(node('Spec “Platform-Native'), press('Open')) },
  analytics: { at: '/analytics' },
  'analytics-time': { at: '/analytics?tab=time' },
  docs: { at: '/docs' },
  'docs-page': { at: '/docs/guide/board' },
  settings: { at: '/settings' },
  'settings-harness': { at: '/settings?tab=harness' },
  'settings-appearance': { at: '/settings?tab=appearance' },
  'settings-github': { at: '/settings?tab=github' },
  'settings-about': { at: '/settings?tab=about' },
  unknown: { at: '/no-such-page' },

  search: { at: '/board', open: async (page) => { await page.keyboard.press('ControlOrMeta+k'); await page.keyboard.type('re'); } },
  shortcuts: { at: '/board', open: keys('?') },
  'chat-window': { at: '/board', open: press('Chat') },
  terminal: { at: '/board', open: press('Terminal'), settle: 800, foreign: '.xterm' },
  workspaces: { at: '/board', open: press(/^Workspace:/), wide: true },
  'workspace-settings': { at: '/board', open: steps(press(/^Workspace:/), press(/^Settings of/)), wide: true },
  'new-workspace': { at: '/board', open: steps(press(/^Workspace:/), press('New workspace')), wide: true },
  folded: { at: '/board', open: press('Narrow the navigation'), wide: true },
  navigation: { at: '/board', open: press('Open the navigation'), narrow: true },
};

/** The value of --name on the command line. */
export function arg(name, fallback) {
  const i = process.argv.indexOf(`--${name}`);
  if (i === -1) return fallback;
  const next = process.argv[i + 1];
  return next === undefined || next.startsWith('--') ? true : next;
}

/** The scenes that --only names, or all of them. */
export function chosen() {
  const only = arg('only', '');
  const names = typeof only === 'string' && only ? only.split(',').map((s) => s.trim()) : Object.keys(SCENES);
  const unknown = names.filter((n) => !SCENES[n]);
  if (unknown.length) throw new Error(`no such scene: ${unknown.join(', ')}. There are: ${Object.keys(SCENES).join(', ')}`);
  return names;
}

// The browser repeats a failed request without its address, and Excalidraw asks
// for an event that browsers no longer give.
const NO_FAULT = /^Failed to load resource|^Permissions policy violation: unload/;

/** Opens a scene in a page of its own, so that nothing of one reaches the next. */
export async function visit(browser, base, name, { width, height, theme = 'light', scale = 1 }) {
  const scene = SCENES[name];
  const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: scale, colorScheme: theme, reducedMotion: 'reduce' });
  await context.addInitScript((t) => localStorage.setItem('wallfacer-theme', t), theme);
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('response', (r) => { if (r.status() >= 400) errors.push(`${r.request().method()} ${new URL(r.url()).pathname} answered ${r.status()}`); });
  page.on('console', (m) => { if (m.type() === 'error' && !NO_FAULT.test(m.text())) errors.push(m.text()); });
  await page.goto(base + scene.at, { waitUntil: 'load' });
  // The streams of the console stay open, so the page is never idle. It is
  // ready once the frame stands and nothing says that it is loading.
  await page.locator('.app-main').waitFor();
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]')).catch(() => errors.push('something is still loading after 8 seconds'));
  await page.waitForTimeout(400);
  await scene.open?.(page);
  await page.waitForTimeout(scene.settle ?? 300);
  return { page, errors, close: () => context.close() };
}

/** Runs work(item) over all items, a few at a time. */
export async function inParallel(items, count, work) {
  const queue = [...items];
  await Promise.all(Array.from({ length: count }, async () => { while (queue.length) await work(queue.shift()); }));
}
