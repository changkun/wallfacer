import { expect, test, vi } from 'vitest';
import { alerts, control, FakeStream, field, fill, later, press, Refusal, settle, textIn, textsIn, wordsOf, type Said } from '../../tests/page';
import type { CheckState, HookRun, ShippingChanges } from '../api/types.gen';
import type { Coming } from './facts';
import { aChange, aPage, aPull, aRepository, commit, minutesAgo, openShipping as open, pressLine, work } from '../../tests/shipping';
import { choose } from '../../tests/projects';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';

const part = (name: string) => document.querySelector(`main [aria-label="${name}"]`)!;
/** The rows of a part of the page, each with its words from left to right. */
const rows = (name: string) => [...part(name).querySelectorAll('li')].map((li) => [...li.querySelectorAll('.ship-row__text > *, .ship-row__mark, .ship-row__action')].map(wordsOf).filter(Boolean).join(' '));
const heading = () => textsIn(document.querySelector('h1')!);
const about = () => wordsOf(document.querySelector('.standing__about')!);
const tabs = () => [...document.querySelectorAll('[role="tab"]')].map(wordsOf);
const tab = (name: string) => press(name, document.querySelector('[role="tablist"]')!);

test('each pull request and each task in line has the one fact that matters', async () => {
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
  expect(rows('Pending')).toEqual([
    'queued 1st in the merge queue, about 6m',
    'broken 1 of 6 checks failed',
    'asked anna and bob requested changes',
    'conflict Conflicts with main',
    'running 2 of 5 checks passed',
    'good Approved, 5 checks passed',
    'in review Waiting for a review',
    'checked here Checking',
    'behind it 2nd in queue',
    'far behind 13th in queue',
  ]);
});

test('a press on a row opens its page, and the arrow what is known of it', async () => {
  const task = work('New logo', { pull: aPull() });
  const { router } = await open(aPage({ coming: [task] }), { 'GET /shipping/checks': { checks: [] } });
  expect(() => control('#8 on GitHub')).toThrow();
  await press('Checks of New logo');
  expect(control('Checks of New logo').getAttribute('aria-expanded')).toBe('true');
  expect(control('#8 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
  expect(router.currentRoute.value.path).toBe('/shipping');
  await pressLine('New logo');
  expect(router.currentRoute.value.query.task).toBe('New logo');
});

test('a pull request of somebody else opens for a review', async () => {
  const theirs = (over = {}) => work('', { task: null, pull: aPull({ title: 'Fix a typo', ...over }) });
  await open(aPage({ others: [theirs({ waits_for_me: true }), theirs({ number: 9, title: 'Newer tools' })], others_total: 60 }));
  expect(rows('Waiting')).toEqual(['Fix a typo anna · Waiting for your review Review']);
  expect(rows('Pending')).toEqual(['Newer tools anna · 5 checks passed']);
  expect(wordsOf(part('Pending'))).toContain('58 more on GitHub');
  for (const way of ['Fix a typo', 'Review']) expect(control(way).getAttribute('href')).toBe('/shipping/review?folder=/code/tally&number=8');
});

test('the page begins with how much is ready to release, in tasks, and the work is below', async () => {
  await open(aPage());
  expect(heading()).toBe('1 task to release');
  expect(document.querySelector('h1')!.title).toBe('6 commits since v0.7.0');
  expect(about()).toMatch(/^Last release v0\.7\.0, Oct 2/);
  expect(control('Release…').classList).not.toContain('ghost');
  expect(tabs()).toEqual(['Unreleased', 'Releases']);
  expect(rows('Commits')).toEqual(['New logo Checks: running 5m ago', 'fix a typo 3h ago', 'Smaller menus 3h ago']);
  expect(document.querySelector('main figure')).toBeNull();
  expect(control('tally on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally');
});

test('a release that was not made by itself has its reason, and the next one is marked', async () => {
  const failed = { commit: commit(2), version: 'v0.7.1', at: minutesAgo(5), reason: 'The remote repository did not take the tag, so nothing was released.' };
  const [last] = aRepository().releases;
  await open(aPage({ repositories: [
    aRepository({ folder: '/code/site', name: 'site' }),
    aRepository({ failed_release: failed, releases: [{ ...last!, automatic: true }, { ...last!, tag: 'v0.6.0' }] }),
  ] }));
  expect(textsIn(part('Waiting'))).toBe(`v0.7.1 of tally was not released ${failed.reason} 5m ago`);
  await pressLine('v0.7.1 of tally was not released');
  expect(textsIn(part('Waiting'))).toBe(`v0.7.1 of tally was not released 5m ago ${failed.reason} Commit: 2222222`);
  expect(control('tally on GitHub'), 'the page opens with it').toBeTruthy();
  await tab('Releases');
  expect([...part('Releases').querySelectorAll('.release__size')].map(wordsOf)).toEqual(['31 tasks, automatic', '31 tasks']);
});

test('the heading fits what there is to release', async () => {
  const shown = async (over: Parameters<typeof aRepository>[0]) => {
    document.body.innerHTML = '';
    await open(aPage({ repositories: [aRepository(over)] }));
    return [heading(), about()];
  };
  const [logo, typo] = aRepository().waiting;
  const last = expect.stringMatching(/^Last release v0\.7\.0, Oct 2/);
  const nothing = expect.stringMatching(/^Nothing to release · Last release v0\.7\.0, Oct 2/);
  expect(await shown({ waiting: [], waiting_total: 0 })).toEqual([nothing, nothing]); // one line, and no heading above it
  expect(document.querySelector('.standing')).toBeNull();
  expect(tabs()).toEqual([]); // one alone is no choice
  expect(() => control('Release…')).toThrow();
  expect(await shown({ releases: [], next: [] })).toEqual(['1 task to release', 'No release yet']);
  expect(await shown({ releasable: '' })).toEqual(['2 tasks not released', 'No commit after v0.7.0 has passed its checks.']);
  // The commit that passed is older than what the page has.
  expect(await shown({ releasable: commit(9) })).toEqual(['2 tasks not released', last]);
  expect(await shown({ by_tag: false })).toEqual(['2 tasks not released', last]);
  expect(() => control('Release…')).toThrow();
  // A task that landed twice is one, and what no task has made is only known in commits.
  expect(await shown({ waiting: [logo!, { ...logo!, commit: commit(4), came_with: commit(4) }], releasable: logo!.commit })).toEqual(['1 task to release', last]);
  expect(await shown({ waiting: [typo!], waiting_total: 1 })).toEqual(['1 commit to release', last]);
});

test('a repository without releases has its commits and no number', async () => {
  await open(aPage({ repositories: [aRepository({ by_tag: false, releases: [], next: [] })] }));
  expect(document.querySelector('.standing')).toBeNull();
  expect(tabs()).toEqual([]);
  expect(() => control('Release…')).toThrow();
});

test('what an agent repairs is on its way and does not wait', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [], others: true, repair: { id: 't9', title: 'Repair the checks' } };
  await open(aPage({ repositories: [aRepository({ failure })] }));
  expect(rows('Pending')).toEqual(['main is failing Being fixed in “Repair the checks”']);
  expect(document.querySelector('[aria-label="Waiting"]')).toBeNull();
});

test('without releases, what comes onto the branch stands above what is on it', async () => {
  const none = { by_tag: false, releases: [], next: [], problem: 'not_connected' as const };
  const shown = async (coming: Coming[]) => {
    document.body.innerHTML = '';
    await open(aPage({ repositories: [aRepository(none)], coming }));
    return [...document.querySelectorAll('main h2')].map(wordsOf);
  };
  expect(await shown([work('Quote in a reply')])).toEqual(['Pending', 'Commits']);
  expect(control('Connect…')).toBeTruthy();
  expect(control('New logo')).toBeTruthy();
  // One list alone needs no name.
  expect(await shown([])).toEqual([]);
});

test('the commits beyond the page are loaded in parts', async () => {
  const many = (from: number, to: number) => Array.from({ length: to - from }, (_, i) => aChange(`Commit ${from + i}`, (from + i) % 10));
  const parts: Record<string, ShippingChanges> = { [commit(4)]: { changes: many(40, 65), next: commit(5) }, [commit(5)]: { changes: many(65, 70), next: '' } };
  const server = await open(aPage({ repositories: [aRepository({ waiting: many(0, 40), waiting_next: commit(4), waiting_total: 70 })] }), { 'GET /shipping/changes': (_: unknown, { searchParams: q }: URL) => parts[q.get('from')!]! });
  const asked = () => server.calls.filter((c) => c.call === 'GET /shipping/changes').map((c) => c.query);
  expect(rows('Commits')).toHaveLength(30);
  await press('More');
  expect(rows('Commits')).toHaveLength(60);
  expect(asked()).toEqual([{ folder: '/code/tally', release: '', from: commit(4), only: '' }]);
  await press('More');
  expect(rows('Commits')).toHaveLength(70);
  expect(rows('Commits').at(-1)).toContain('Commit 69');
  expect(asked().at(-1)).toMatchObject({ from: commit(5) });
  expect(() => control('More')).toThrow();
});

test('only what waits for a press needs the person', async () => {
  const ready = { ready: true, review: 'approved' as const };
  await open(aPage({
    coming: [
      work('merge it', { pull: aPull({ ...ready, merge: 'now' }) }), work('merges itself', { pull: aPull({ ...ready, auto: true }) }),
      work('is told', { pull: aPull({ checks: { state: 'failed', passed: 0, failed: 1, running: 0, no_result: 0 } }) }), work('merges', { place: 1, step: 'check' }),
    ],
  }));
  expect(rows('Waiting')).toEqual(['merge it Approved, 5 checks passed Merge']);
  expect(rows('Pending')).toHaveLength(3);
});

test('a branch that fails names the tasks that can be the reason', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [{ id: 't1', title: 'New logo' }], others: true, repair: null };
  await open(aPage({ repositories: [aRepository({ failure })] }), { 'GET /shipping/checks': { checks: [] } });
  expect(rows('Waiting')).toEqual([expect.stringMatching(/^main is failing Since .+, New logo Fix$/)]);
  // The branch has no page of its own, so a press on the line opens it.
  await pressLine('main is failing');
  expect(wordsOf(part('Waiting'))).toContain('Commit: store: one lock From New logo or a commit without a task');
  expect(control('New logo', part('Waiting')).getAttribute('href')).toContain('task=t1');
});

test('a branch that fails because of one task can have it taken back', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [{ id: 't1', title: 'New logo' }], others: false, repair: null };
  const page = aPage({ repositories: [aRepository({ failure })] });
  const task = aTask({ id: 't1', title: 'New logo', status: 'done', archived: true, commit_hashes: { '/code/tally': commit(3) } });
  const back = aTask({ id: 't2', title: 'Revert: New logo', status: 'committing', takes_back: 't1' });
  const server = await open(page, { 'GET /tasks/t1': task, 'POST /tasks/t1/take-back': back, 'GET /shipping/checks': { checks: [] } });
  await press('Checks of main is failing');
  await press('Revert');
  Object.assign(page.repositories[0]!, { failure: { ...failure, repair: { id: 't2', title: 'Revert: New logo' } } });
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /tasks/t1/take-back')).toHaveLength(1);
  await press('Checks of main is failing');
  expect(wordsOf(part('Pending'))).toContain('Fix: Revert: New logo');
  expect(() => control('Revert')).toThrow();
});

test('a press has an agent repair the branch, and the page names the task', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [], others: true, repair: null };
  const page = aPage({ repositories: [aRepository({ failure })] });
  const server = await open(page, { 'POST /shipping/repair': { task: { id: 't9', title: 'Repair the checks of main' }, works: true }, 'GET /shipping/checks': { checks: [] } });
  Object.assign(page.repositories[0]!, { failure: { ...failure, repair: { id: 't9', title: 'Repair the checks of main' } } });
  await press('Fix');
  expect(server.sent('POST /shipping/repair')).toEqual([{ folder: '/code/tally' }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The agent of “Repair the checks of main” is working on it']);
  expect(rows('Pending')).toEqual(['main is failing Being fixed in “Repair the checks of main”']);
  await pressLine('main is failing');
  expect(control('Repair the checks of main').getAttribute('href')).toContain('task=t9');
  expect(() => control('Fix')).toThrow();
});

test('what a pull request needs is sent to the agent of its task', async () => {
  const pull = aPull({ ready: true, merge: 'now', review: 'changes_requested', asked_by: ['anna'], tell: true });
  const server = await open(aPage({ coming: [work('Faster search', { pull })] }), { 'POST /shipping/tell': { task: { id: 'Faster search', title: 'Faster search' }, works: false } });
  await press('Fix');
  expect(server.sent('POST /shipping/tell')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['Sent to the agent of “Faster search”']);
});

test('an agent goes on with the pull request of somebody else', async () => {
  const theirs = (over = {}) => ({ repository: 'tally', task: null, place: 0, pull: aPull({ title: 'Newer tools', author: 'bob', ...over }) });
  const page = aPage({ others: [theirs({ continue: true }), theirs({ number: 9, title: 'Typo' })], others_total: 2 });
  const server = await open(page, { 'POST /shipping/continue': { task: { id: 't9', title: 'Newer tools' }, works: true } });
  expect(rows('Pending')[1]).not.toContain('Fix');
  await press('Fix');
  expect(server.sent('POST /shipping/continue')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The agent of “Newer tools” is working on it']);
});

test('Fix says who repairs it: the agent of the task, or a new task', async () => {
  const fix = async (over: Parameters<typeof aPage>[0]) => {
    document.body.innerHTML = '';
    await open(aPage(over));
    return control('Fix').title;
  };
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [{ id: 't1', title: 'New logo' }], others: false, repair: null };
  const failing = (over = {}) => ({ repositories: [aRepository({ failure: { ...failure, ...over } })] });
  expect(await fix(failing())).toBe('Sends the failed checks to the agent of “New logo”');
  expect(await fix(failing({ others: true }))).toBe('Starts a new task that repairs the branch');
  expect(await fix({ coming: [work('Faster search', { pull: aPull({ tell: true }) })] })).toBe('Sends the failed checks and the review comments to the agent of the task');
  expect(await fix({ others: [{ repository: 'tally', task: null, place: 0, pull: aPull({ author: 'bob', continue: true }) }], others_total: 1 }))
    .toBe('Starts a new task for the failed checks and the review comments');
});

test('a pull request that is behind is updated by a press', async () => {
  const behind = (over = {}) => aPull({ behind: true, update: true, ...over });
  const server = await open(aPage({
    coming: [work('search', { pull: behind() }), work('soon', { pull: behind({ merge: 'when_ready' }) }), work('waits', { pull: behind({ review: 'needed' }) })],
    others: [{ repository: 'tally', task: null, place: 0, pull: aPull({ number: 9, behind: true }) }], others_total: 1,
  }), { 'POST /tasks/search/sync': { status: 'syncing' } });
  expect(rows('Waiting')).toEqual(['search Behind main Update', 'soon Behind main Auto-merge']);
  expect(rows('Pending')).toEqual(['waits Waiting for a review', 'Quote in a reply anna · Behind main']);
  const loads = () => server.calls.filter((c) => c.call === 'GET /shipping').length;
  const before = loads();
  await press('Update');
  expect(server.calls.map((c) => c.call)).toContain('POST /tasks/search/sync');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['“search” is being updated from main']);
  expect(loads()).toBe(before + 1);
});

test('of several repositories one is shown, and the address names it', async () => {
  const { router } = await open(aPage({
    repositories: [aRepository({ folder: '/code/web', name: 'web', branch: 'trunk', waiting: [], waiting_total: 0, by_tag: false, next: [], releases: [] }), aRepository()],
    coming: [work('queued', { place: 1, step: 'publish' }), work('page', { repository: 'web', pull: aPull({ conflict: true }) })],
  }));
  const chosen = () => textsIn(part('Repositories').querySelector('[aria-current="true"]')!);
  // Without a choice it is the one that has something to release.
  expect([chosen(), heading()]).toEqual(['tally Checks on main passed 2 tasks', '1 task to release']);
  expect(rows('Pending')).toEqual(['queued Pushing']);
  await press(/^web/);
  expect(router.currentRoute.value.query.repository).toBe('web');
  expect([chosen(), document.querySelector('.standing')]).toEqual(['web Checks on trunk passed trunk', null]);
  expect(rows('Pending')).toEqual(['page Conflicts with trunk']);
  await press(/^tally(?! on)/);
  await press('Release…');
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Release tally');
});

test('a repository that fails is shown before one with something to release', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [], others: true, repair: null };
  await open(aPage({ repositories: [aRepository(), aRepository({ folder: '/code/web', name: 'web', failure })] }));
  expect(rows('Waiting').join()).toContain('main of web is failing');
  expect(wordsOf(part('Repositories').querySelector('[aria-current="true"]')!)).toContain('web');
});

test('GitHub is connected from the list that its checks would be in', async () => {
  await open(aPage({ repositories: [aRepository({ problem: 'not_connected', known_at: null })] }));
  expect(wordsOf(part('Unreleased'))).toContain('Connect GitHub to see checks and pull requests.');
  expect(control('Connect…').getAttribute('href')).toBe('/settings?tab=github');
});

test('a page that could not be loaded is not called empty', async () => {
  await open(new Refusal(500, 'Git does not answer.'));
  expect(alerts()[0]).toContain('The repositories could not be loaded. Git does not answer.');
  expect(heading()).toBe('Shipping');
});

test('a workspace without a repository says so, and opens its folders', async () => {
  await open(aPage({ repositories: [] }));
  expect(document.body.textContent).toContain('No folder of this workspace is a git repository');
  expect(control('Folders…').getAttribute('href')).toBe('/settings?tab=workspace');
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
  await press('Release…');
  expect(textIn(field('Notes'))).toBe('- Fix a typo\n- Smaller menus');
  await press('v0.8.0');
  await fill(field('Notes'), 'Menus are smaller.');
  await press('Release v0.8.0');
  expect(server.sent('POST /shipping/release')).toEqual([{ folder: '/code/tally', commit: commit(2), version: 'v0.8.0', notes: 'Menus are smaller.', reason: '' }]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(server.calls.filter((c) => c.call === 'GET /shipping')).toHaveLength(2);
  // What the tag starts is seen without looking for it.
  expect(part('Releases')).toBeTruthy();
});

test('a release begins with the version and the notes of its commit, and what the person has changed stays', async () => {
  const drafts: Record<string, Said<'GET /shipping/release'>> = {
    [commit(2)]: { version: 'v0.8.0', notes: '- Sort by date\n- Smaller menus' }, [commit(1)]: { version: 'v0.7.1', notes: '- Smaller menus' },
  };
  const server = await open(aPage(), {
    'GET /shipping/release': (_: unknown, url: URL) => drafts[url.searchParams.get('commit')!]!, 'POST /shipping/release': { tag: 'v1.0.0', output: '' },
  });
  const begins = () => [wordsOf(document.querySelector('[aria-label="Version"] [aria-pressed="true"]')!), textIn(field('Notes'))];
  await press('Release…');
  expect(begins()).toEqual(['v0.8.0', '- Sort by date\n- Smaller menus']);
  await choose('Commit', /^1111111/);
  expect(begins()).toEqual(['v0.7.1', '- Smaller menus']);
  await press('v1.0.0');
  await fill(field('Notes'), 'The menus take less room.');
  await choose('Commit', /^2222222/);
  expect(begins()).toEqual(['v1.0.0', 'The menus take less room.']);
  await press('Release v1.0.0');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ commit: commit(2), version: 'v1.0.0', notes: 'The menus take less room.' }]);
});

test('another commit is not released with the version and the notes of the one before', async () => {
  const first = later<Said<'GET /shipping/release'>>();
  let older = () => first.answer;
  await open(aPage(), {
    'GET /shipping/release': (_: unknown, url: URL) => (url.searchParams.get('commit') === commit(2) ? { version: 'v0.8.0', notes: '- Sort by date' } : older()),
  });
  const release = () => [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].at(-1)!;
  await press('Release…');
  expect([wordsOf(release()), release().disabled]).toEqual(['Release v0.8.0', false]);
  await choose('Commit', /^1111111/);
  expect(release().disabled).toBe(true);
  first.give(new Refusal(500, 'The changes of this repository could not be read.'));
  await settle();
  expect(alerts().join()).toContain('The version and the notes could not be loaded. The changes of this repository could not be read.');
  expect(release().disabled).toBe(true);
  older = async () => ({ version: 'v0.7.1', notes: '- Smaller menus' });
  await press('Retry');
  expect([wordsOf(release()), release().disabled, textIn(field('Notes'))]).toEqual(['Release v0.7.1', false, '- Smaller menus']);
});

test('a release says when it has more changes than its notes', async () => {
  for (const [waiting_next, more] of [['', false], [commit(9), true]] as const) {
    document.body.innerHTML = '';
    await open(aPage({ repositories: [aRepository({ waiting_next })] }));
    await press('Release…');
    expect(document.body.textContent!.includes('Older changes are not listed.')).toBe(more);
  }
});

test('a release that a rule leaves to the owners needs a reason', async () => {
  const server = await open(aPage({ repositories: [aRepository({ by_owners: 'reason' })] }), { 'POST /shipping/release': { tag: 'v0.8.0', output: '' } });
  await press('Release…');
  await press('v0.8.0');
  const release = () => control('Release v0.8.0') as HTMLButtonElement;
  expect(release().disabled).toBe(true);
  await fill(field('Reason'), ' No owner answers ');
  expect(release().disabled).toBe(false);
  await press('Release v0.8.0');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ version: 'v0.8.0', reason: 'No owner answers' }]);
});

test('nobody but an owner releases where the rule has no exception', async () => {
  await open(aPage({ repositories: [aRepository({ by_owners: 'never' })] }));
  const button = control('Release…') as HTMLButtonElement;
  expect([button.disabled, button.title]).toEqual([true, 'Only owners of your organization can release.']);
});

test('an older commit can be released, with a version of another form', async () => {
  const server = await open(aPage(), { 'POST /shipping/release': { tag: '2026.12', output: '' } });
  await press('Release…');
  await choose('Commit', /^1111111/);
  await press('Another');
  expect((control(/^Release ?$/, document.querySelector('[role="dialog"]')!) as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Another version'), '2026.12');
  await press('Release 2026.12');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ commit: commit(1), version: '2026.12' }]);
});

test('a command that failed leaves the dialog open with what it printed', async () => {
  await open(aPage({ repositories: [aRepository({ command: 'make release VERSION={version}' })] }), {
    'POST /shipping/release': new Refusal(409, 'The command ended without making the tag.'),
  });
  await press('Release…');
  expect(document.body.textContent).toContain('make release VERSION=v0.7.1 runs in /code/tally and releases 1 task.');
  expect(() => field('Notes')).toThrow();
  await press('Release v0.7.1');
  expect(alerts().join()).toContain('tally was not released. The command ended without making the tag.');
});

test('a release waits for the hooks that would follow it to be allowed', async () => {
  const { router } = await open(aPage(), { 'POST /shipping/release': new Refusal(409, 'The hooks of this repository are not allowed yet.', 'hooks_not_allowed') });
  await press('Release…');
  await press('Release v0.7.1');
  expect(alerts().join()).toContain('tally was not released. The hooks of this repository are not allowed yet.');
  await press('Allow…');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect([router.currentRoute.value.path, router.currentRoute.value.query]).toEqual(['/settings', { tab: 'hooks', repository: '/code/tally' }]);
});

test('a release that is made all the same says what went wrong after it', async () => {
  await open(aPage(), { 'POST /shipping/release': { tag: 'v0.7.1', output: '', problem: 'The hooks for after a release did not all start.' } });
  await press('Release…');
  await press('Release v0.7.1');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(useToastStore().toasts.map((t) => `${t.kind}: ${t.message}`)).toContain('error: The hooks for after a release did not all start.');
});

test('a version has what ran after it here, which can run again', async () => {
  const run = (id: string, name: string, over: Partial<HookRun> = {}): HookRun => ({ id, name, kind: 'command', moment: 'released', of: name, folder: '/code/tally', trees: {}, started: minutesAgo(5), ended: minutesAgo(4), outcome: 'passed', version: 'v0.7.0', ...over });
  let runs = [run('1', 'npm publish', { outcome: 'failed' }), run('2', 'make announce', { version: 'v0.6.0' })];
  const AGAIN = 'POST /shipping/hooks/1/again';
  const server = await open(aPage(), {
    'GET /shipping/hooks': () => ({ runs }),
    [AGAIN]: () => { runs = [run('3', 'npm publish', { outcome: undefined, ended: undefined })]; return { status: 'running' }; },
    'GET /shipping/changes': { changes: [], next: '' },
  }, '/shipping?tab=releases');
  expect(server.calls.find((c) => c.call === 'GET /shipping/hooks')!.query).toEqual({ folder: '/code/tally' });
  expect(textsIn(part('Releases').querySelector('.release')!)).toMatch(/^v0\.7\.0 npm publish: Failed/);
  await press('v0.7.0');
  const checks = () => [...part('Hooks').querySelectorAll('.check')].map(textsIn);
  expect(checks()).toEqual(['npm publish Failed']);
  await press(/^npm publish/, part('Hooks'));
  FakeStream.of('/shipping/hooks/1/output').print('no access');
  await expect.poll(() => textsIn(part('Hooks'))).toContain('no access');
  await press('Rerun');
  expect(server.sent(AGAIN)).toHaveLength(1);
  expect(checks()).toEqual(['npm publish Running']);
  expect(() => control('Rerun')).toThrow();
});

test('what runs after a release is followed until it has ended', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  try {
    const run: HookRun = { id: '1', name: 'npm publish', kind: 'command', moment: 'released', of: 'a', folder: '/code/tally', trees: {}, started: minutesAgo(1), version: 'v0.7.0' };
    let runs = [run];
    const server = await open(aPage(), { 'GET /shipping/hooks': () => ({ runs }) }, '/shipping?tab=releases');
    const line = () => textsIn(part('Releases').querySelector('.release')!);
    const asked = () => server.calls.filter((c) => c.call === 'GET /shipping/hooks').length;
    expect(line()).toContain('Hooks are running');
    runs = [{ ...run, ended: minutesAgo(0), outcome: 'passed' }];
    vi.advanceTimersByTime(3_000);
    await settle();
    expect(line()).toContain('npm publish passed');
    const before = asked();
    vi.advanceTimersByTime(60_000);
    await settle();
    expect(asked()).toBe(before);
  } finally {
    vi.useRealTimers();
  }
});

test('nothing can be released while no commit has passed', async () => {
  await open(aPage({ repositories: [aRepository({ releasable: '' })] }));
  const button = control('Release…') as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  expect(button.title).toBe('No commit after v0.7.0 has passed its checks.');
});

test('the first release is named by the person', async () => {
  const server = await open(aPage({ repositories: [aRepository({ releases: [], next: [] })] }), {
    'GET /shipping/release': { version: '', notes: '- Smaller menus' }, 'POST /shipping/release': { tag: 'v0.1.0', output: '' },
  });
  await press('Release…');
  await fill(field('Version'), 'v0.1.0');
  await press('Release v0.1.0');
  expect(server.sent('POST /shipping/release')).toMatchObject([{ version: 'v0.1.0' }]);
});

test('a second release does not start beside one that is made', async () => {
  await open(aPage({ repositories: [aRepository({ releasing: true })] }));
  expect((control('Releasing…') as HTMLButtonElement).disabled).toBe(true);
});

test('a version opens its commits and what its tag started', async () => {
  const run = (name: string, state: CheckState) => ({ name, state, url: `https://github.example/${name}`, at: minutesAgo(2) });
  const releases = [
    { tag: 'v0.8.0', at: minutesAgo(3), tasks: 2, url: 'https://github.example/v0.8.0', commits: 40, kinds: [{ name: 'fix', commits: 30 }, { name: '', commits: 10 }] },
    { tag: 'v0.7.0', at: '2026-10-02T10:00:00Z', tasks: 0, url: '', commits: 9, kinds: [{ name: '', commits: 9 }] },
  ];
  const server = await open(aPage({ repositories: [aRepository({ releases })] }), {
    'GET /shipping/runs': { runs: [run('Release', 'passed'), run('Image', 'running')] },
    'GET /shipping/changes': (_: unknown, { searchParams: q }: URL) => (q.get('from') ? { changes: [aChange('Two menus', 2)], next: '' } : { changes: [aChange('one lock', 1)], next: commit(2) }),
  }, '/shipping?tab=releases');
  const lines = [...part('Releases').querySelectorAll('.release')];
  expect(lines.map(textsIn)).toEqual([expect.stringMatching(/^v0\.8\.0 1 of 2 workflows finished 2 tasks /), expect.stringMatching(/^v0\.7\.0 9 commits /)]);
  expect(control('v0.8.0 on GitHub').getAttribute('href')).toBe('https://github.example/v0.8.0');
  await press('v0.8.0');
  expect(control('Image').getAttribute('href')).toBe('https://github.example/Image');
  expect(rows('Releases').join()).toContain('one lock');
  await press('More');
  expect(rows('Releases').join()).toMatch(/one lock.*Two menus/);
  expect(server.calls.filter((c) => c.call === 'GET /shipping/changes').map((c) => c.query)).toEqual([
    { folder: '/code/tally', release: 'v0.8.0', from: '', only: '' }, { folder: '/code/tally', release: 'v0.8.0', from: commit(2), only: '' },
  ]);
});

test('each environment names the commit that runs there', async () => {
  const deployed = [
    { environment: 'production', commit: commit(1), at: minutesAgo(9), url: 'https://github.example/run/1', state: 'running' as const, waits: true },
    { environment: 'staging', commit: commit(3), at: minutesAgo(65), url: 'https://staging.example', state: 'passed' as const, waits: false },
  ];
  await open(aPage({ repositories: [aRepository({ deployed })] }));
  expect(rows('Waiting')).toEqual([expect.stringMatching(/^production Waiting for approval.* 1111111Approve/)]);
  const leads = (name: string, within: Element) => control(name, within as HTMLElement).getAttribute('href');
  expect(leads('Commit 1111111', part('Waiting'))).toBe(`/shipping/commit?folder=/code/tally&commit=${commit(1)}`);
  await tab('Releases');
  expect([...part('Deployments').querySelectorAll('li')].map(textsIn)).toEqual(['Waiting for approval production Waiting · 1111111', 'Deployed staging 1h ago · 3333333']);
  expect([leads('staging', part('Deployments')), leads('Commit 3333333', part('Deployments'))]).toEqual(['https://staging.example', `/shipping/commit?folder=/code/tally&commit=${commit(3)}`]);
});
