import { expect, test, vi } from 'vitest';
import { alerts, control, field, fill, press, Refusal, settle, textIn, wordsOf } from '../../tests/page';
import { aPage, aPull, aRepository, commit, minutesAgo, openShipping as open, work } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';

const rows = (section: string) => {
  const title = [...document.querySelectorAll('h3')].find((h) => h.textContent === section);
  if (!title) throw new Error(`no section ${section}`);
  return [...title.closest('section')!.querySelectorAll('li')].map((li) => [...li.children].map(wordsOf).filter(Boolean).join(' '));
};
const sections = () => [...document.querySelectorAll('h3')].map((h) => h.textContent);

test('each piece of work says the one thing that matters', async () => {
  const checks = { state: 'running' as const, passed: 2, failed: 0, running: 3, no_result: 0 };
  await open(aPage({
    coming: [
      work('queued', { pull: aPull({ queue: { position: 1, seconds: 350, fails: false } }) }),
      work('broken', { pull: aPull({ checks: { ...checks, state: 'failed', failed: 1 }, review: 'changes_requested', asked_by: ['anna'] }) }),
      work('asked', { pull: aPull({ checks, review: 'changes_requested', asked_by: ['anna', 'bob'] }) }),
      work('conflict', { pull: aPull({ conflict: true, checks }) }),
      work('running', { pull: aPull({ checks }) }),
      work('good', { pull: aPull({ ready: true, review: 'approved' }) }),
      work('in review', { pull: aPull({ review: 'needed' }) }),
      work('checked here', { place: 1, step: 'check' }),
      work('behind it', { place: 2 }),
      work('far behind', { place: 13 }),
    ],
  }));
  expect(rows('On the way to main').map((r) => r.replace(' #8', ''))).toEqual([
    'queued 1st in the merge queue, about 6m',
    'broken 1 of 6 checks failed',
    'asked anna and bob asked for changes',
    'conflict Conflicts with main',
    'running 2 of 5 checks passed',
    'good Approved, 5 checks passed',
    'in review Waits for a review',
    'checked here Checking',
    'behind it 2nd in line',
    'far behind 13th in line',
  ]);
  expect(control('queued').getAttribute('href')).toContain('task=queued');
  expect(control('#8 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
});

test('a pull request of somebody else opens for a review', async () => {
  await open(aPage({ others: [work('', { task: null, pull: aPull({ title: 'Fix a typo', waits_for_me: true }) })], others_total: 60 }));
  expect(rows('By others')[0]).toBe('Fix a typo #8 anna · Waits for your review Review');
  expect(document.body.textContent).toContain('the last 1 of 60');
  for (const way of ['Fix a typo', 'Review']) expect(control(way).getAttribute('href')).toBe('/shipping/review?folder=/code/tally&number=8');
  expect(control('#8 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
});

test('what waits for a release, and the releases', async () => {
  await open(aPage());
  expect(document.body.textContent).toContain('2 tasks and 1 other commit since v0.7.0');
  expect(rows('Not released yet')).toEqual(['New logo 33333333 5m ago', 'fix a typo 22222222 3h ago', 'Smaller menus 11111111 3h ago']);
  expect(rows('Released')[0]).toContain('v0.7.0 Oct 2 31 tasks');
  expect(document.body.textContent).toContain('No work is on the way to main.');
});

test('a branch that fails names the work that can be the reason', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [{ id: 't1', title: 'New logo' }], others: true, repair: null };
  await open(aPage({ repositories: [aRepository({ failure })] }));
  const notice = document.querySelector('[aria-label="main fails"]')!;
  expect(wordsOf(notice)).toMatch(/^main fails since .+33333333 store: one lock · from New logo or a commit without a taskChecksFix it$/);
  expect(control('New logo', notice).getAttribute('href')).toContain('task=t1');
});

test('a branch that fails because of one task can have it taken back', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [{ id: 't1', title: 'New logo' }], others: false, repair: null };
  const page = aPage({ repositories: [aRepository({ failure })] });
  const task = aTask({ id: 't1', title: 'New logo', status: 'done', archived: true, commit_hashes: { '/code/tally': commit(3) } });
  const back = aTask({ id: 't2', title: 'Take back: New logo', status: 'committing', takes_back: 't1' });
  const server = await open(page, { 'GET /tasks/t1': task, 'POST /tasks/t1/take-back': back });
  await press('Take back');
  Object.assign(page.repositories[0], { failure: { ...failure, repair: { id: 't2', title: 'Take back: New logo' } } });
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /tasks/t1/take-back')).toHaveLength(1);
  expect(wordsOf(document.querySelector('[aria-label="main fails"]')!)).toContain('It is repaired in Take back: New logo');
  expect(() => control('Take back')).toThrow();
});

test('a press has an agent repair the branch, and the page names the task', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [], others: true, repair: null };
  const page = aPage({ repositories: [aRepository({ failure })] });
  const server = await open(page, { 'POST /shipping/repair': { task: { id: 't9', title: 'Repair the checks of main' }, works: true } });
  Object.assign(page.repositories[0], { failure: { ...failure, repair: { id: 't9', title: 'Repair the checks of main' } } });
  await press('Fix it');
  expect(server.sent('POST /shipping/repair')).toEqual([{ folder: '/code/tally' }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The agent of “Repair the checks of main” works on it']);
  const notice = document.querySelector('[aria-label="main fails"]')!;
  expect(wordsOf(notice)).toContain('It is repaired in Repair the checks of main');
  expect(control('Repair the checks of main', notice).getAttribute('href')).toContain('task=t9');
  expect(() => control('Fix it')).toThrow();
});

test('what a pull request needs is sent to the agent of its task', async () => {
  const pull = aPull({ ready: true, merge: 'now', review: 'changes_requested', asked_by: ['anna'], tell: true });
  const server = await open(aPage({ coming: [work('Faster search', { pull })] }), { 'POST /shipping/tell': { task: { id: 'Faster search', title: 'Faster search' }, works: false } });
  await press('Send to the agent');
  expect(server.sent('POST /shipping/tell')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['“Faster search” has it, and works on it later']);
});

test('an agent goes on with the pull request of somebody else', async () => {
  const theirs = (over = {}) => ({ repository: 'tally', task: null, place: 0, pull: aPull({ title: 'Newer tools', author: 'bob', ...over }) });
  const page = aPage({ others: [theirs({ continue: true }), theirs({ number: 9, title: 'Typo' })], others_total: 2 });
  const server = await open(page, { 'POST /shipping/continue': { task: { id: 't9', title: 'Newer tools' }, works: true } });
  expect(rows('By others')[1]).not.toContain('Continue');
  await press('Continue in a task');
  expect(server.sent('POST /shipping/continue')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The agent of “Newer tools” works on it']);
});

test('a pull request that is behind is updated by a press', async () => {
  const behind = (over = {}) => aPull({ behind: true, update: true, ...over });
  const server = await open(aPage({
    coming: [work('search', { pull: behind() }), work('soon', { pull: behind({ merge: 'when_ready' }) }), work('waits', { pull: behind({ review: 'needed' }) })],
    others: [{ repository: 'tally', task: null, place: 0, pull: aPull({ number: 9, behind: true }) }], others_total: 1,
  }), { 'POST /tasks/search/sync': { status: 'syncing' } });
  // GitHub merges the second one by itself, and is given what is new for it.
  expect(rows('On the way to main')).toEqual(['search #8 Behind main Update', 'soon #8 Behind main Merge when ready', 'waits #8 Waits for a review']);
  expect(rows('By others')).toEqual(['Quote in a reply #9 anna · Behind main']);
  const loads = () => server.calls.filter((c) => c.call === 'GET /shipping').length;
  const before = loads();
  await press('Update');
  expect(server.calls.map((c) => c.call)).toContain('POST /tasks/search/sync');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['“search” gets what is new on main']);
  expect(loads()).toBe(before + 1);
});

test('with several repositories each row names its own, and each has its own releases', async () => {
  await open(aPage({
    repositories: [aRepository(), aRepository({ folder: '/code/web', name: 'web', branch: 'trunk', waiting: [], by_tag: false, next: [], releases: [] })],
    coming: [work('queued', { place: 1, step: 'publish' }), work('page', { repository: 'web', pull: aPull({ conflict: true }) })],
  }));
  expect(rows('On the way to its branch')).toEqual(['queued tally · Pushing', 'page #8 web · Conflicts with trunk']);
  expect([...document.querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['tally', 'web']);
});

test('a repository without releases shows what is on its branch', async () => {
  await open(aPage({ repositories: [aRepository({ by_tag: false, next: [], releases: [] })] }));
  expect(sections()).toEqual(['On main']);
  expect(() => control('Release')).toThrow();
});

test('the reason why GitHub says nothing is given once', async () => {
  await open(aPage({ repositories: [aRepository({ problem: 'not_connected' }), aRepository({ folder: '/code/web', name: 'web', problem: 'not_connected' })] }));
  expect(document.body.textContent!.split('Connect GitHub to see checks')).toHaveLength(2);
  expect(control('Settings').getAttribute('href')).toBe('/settings?tab=github');
});

test('a page that could not be loaded is not called empty', async () => {
  await open(new Refusal(500, 'Git does not answer.'));
  expect(alerts()[0]).toContain('The state of the work could not be loaded. Git does not answer.');
  expect(document.body.textContent).not.toContain('No work is on the way');
});

test('the page is asked again while it is seen, and when a task moves on', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  try {
    const server = await open(aPage());
    const asked = () => server.calls.filter((c) => c.call === 'GET /shipping').length;
    expect(asked()).toBe(1);
    vi.advanceTimersByTime(30_000);
    await settle();
    expect(asked()).toBe(2);
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    document.dispatchEvent(new Event('visibilitychange'));
    vi.advanceTimersByTime(300_000);
    await settle();
    expect(asked()).toBe(2);
    hidden.mockRestore();
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(asked()).toBe(3);
    useTaskStore().put(aTask({ id: 't9', status: 'committing' }));
    await settle();
    expect(asked()).toBe(4);
  } finally {
    vi.useRealTimers();
  }
});

test('a release has the newest commit that passed and the next version', async () => {
  const server = await open(aPage(), { 'POST /shipping/release': { tag: 'v0.8.0', output: '' } });
  await press('Release');
  expect(textIn(field('Notes'))).toBe('- fix a typo\n- Smaller menus');
  await press('v0.8.0');
  await fill(field('Notes'), 'Menus are smaller.');
  await press('Release v0.8.0');
  expect(server.sent('POST /shipping/release')).toEqual([{ folder: '/code/tally', commit: commit(2), version: 'v0.8.0', notes: 'Menus are smaller.', reason: '' }]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(server.calls.filter((c) => c.call === 'GET /shipping')).toHaveLength(2);
});

test('a release that a rule leaves to the owners needs a reason', async () => {
  const server = await open(aPage({ repositories: [aRepository({ by_owners: 'reason' })] }), { 'POST /shipping/release': { tag: 'v0.8.0', output: '' } });
  await press('Release');
  await press('v0.8.0');
  const release = () => control('Release v0.8.0') as HTMLButtonElement;
  expect(release().disabled).toBe(true);
  await fill(field('Why you release it'), ' No owner answers ');
  expect(release().disabled).toBe(false);
  await press('Release v0.8.0');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ version: 'v0.8.0', reason: 'No owner answers' }]);
});

test('nobody but an owner releases where the rule has no exception', async () => {
  await open(aPage({ repositories: [aRepository({ by_owners: 'never' })] }));
  const button = control('Release') as HTMLButtonElement;
  expect([button.disabled, button.title]).toEqual([true, 'Only owners of your organization make releases']);
});

test('an older commit can be released, and its notes follow', async () => {
  const server = await open(aPage(), { 'POST /shipping/release': { tag: 'v0.7.1', output: '' } });
  await press('Release');
  await press('Commit');
  await press(/^11111111/);
  expect(textIn(field('Notes'))).toBe('- Smaller menus');
  await press('Another');
  expect((control(/^Release ?$/, document.querySelector('[role="dialog"]')!) as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Another version'), '2026.12');
  await press('Release 2026.12');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ commit: commit(1), version: '2026.12' }]);
});

test('a command that failed leaves the dialog open with what it said', async () => {
  await open(aPage({ repositories: [aRepository({ command: 'make release VERSION={version}' })] }), {
    'POST /shipping/release': new Refusal(409, 'The command ended without making the tag.'),
  });
  await press('Release');
  expect(document.body.textContent).toContain('make release VERSION=v0.7.1 runs in /code/tally');
  expect(() => field('Notes')).toThrow();
  await press('Release v0.7.1');
  expect(alerts().join()).toContain('tally was not released. The command ended without making the tag.');
});

test('nothing can be released while no commit has passed', async () => {
  await open(aPage({ repositories: [aRepository({ releasable: '' })] }));
  const button = control('Release') as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  expect(button.title).toBe('No commit after v0.7.0 has passed its checks');
});

test('the first release is named by the person', async () => {
  const server = await open(aPage({ repositories: [aRepository({ releases: [], next: [] })] }), { 'POST /shipping/release': { tag: 'v0.1.0', output: '' } });
  await press('Release');
  await fill(field('Version'), 'v0.1.0');
  await press('Release v0.1.0');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ version: 'v0.1.0' }]);
});

test('a second release does not start beside one that is made', async () => {
  await open(aPage({ repositories: [aRepository({ releasing: true })] }));
  expect((control('Releasing…') as HTMLButtonElement).disabled).toBe(true);
});

test('what the newest tag started says how far the release is', async () => {
  const run = (name: string, state: string) => ({ name, state, url: `https://github.example/${name}`, at: minutesAgo(2) });
  const releases = [{ tag: 'v0.8.0', at: minutesAgo(3), tasks: 2, url: '' }, { tag: 'v0.7.0', at: '2026-10-02T10:00:00Z', tasks: 31, url: '' }];
  const server = await open(aPage({ repositories: [aRepository({ releases })] }), { 'GET /shipping/runs': { runs: [run('Release', 'passed'), run('Image', 'running')] } });
  expect(server.calls.filter((c) => c.call === 'GET /shipping/runs').map((c) => c.query)).toEqual([{ folder: '/code/tally', tag: 'v0.8.0' }]);
  expect(rows('Released')[0]).toContain('2 tasks · 1 of 2 workflows finished');
  expect(rows('Released')[1]).toMatch(/31 tasks$/);
  await press(/^Workflows of v0.8.0/);
  expect(control('Image').getAttribute('href')).toBe('https://github.example/Image');
});

test('each environment says which commit runs there', async () => {
  const deployed = [
    { environment: 'production', commit: commit(1), at: minutesAgo(9), url: 'https://github.example/run/1', state: 'running' as const, waits: true },
    { environment: 'staging', commit: commit(3), at: minutesAgo(65), url: 'https://staging.example', state: 'passed' as const, waits: false },
  ];
  await open(aPage({ repositories: [aRepository({ deployed })] }));
  expect(rows('Deployed')).toEqual(['production 11111111 Waits for an approval · 9m ago Approve', 'staging 33333333 Deployed · 1h ago']);
});
