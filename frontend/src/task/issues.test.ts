import { beforeEach, describe, expect, it } from 'vitest';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, windowIs, wordsOf, type Answer, type Answers } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { aTask } from '../../tests/task';
import type { IssueList, IssueNote, TaskAbout } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import EditTaskDialog from './EditTaskDialog.vue';
import NewTaskDialog from './NewTaskDialog.vue';
import { useNewTaskStore } from './newTask';

const HOST = 'https://github.com';
const APP = `${HOST}/acme/app`;
const DOCS = `${HOST}/acme/docs`;

const issue = (source: string, number: number, title: string, over: Partial<IssueNote> = {}): IssueNote => ({
  tracker: 'github', source, id: `${number}`, title, url: `${HOST}/${source}/issues/${number}`, author: 'bob', mine: false, updated_at: '2026-03-01T00:00:00Z', task: null, ...over,
});
const LINEAR = 'https://linear.app/acme/issue';
const inLinear = (name: string, title: string, over: Partial<IssueNote> = {}): IssueNote => ({
  ...issue('', 0, title), tracker: 'linear', source: name.split('-')[0]!, id: name, url: `${LINEAR}/${name}/words`, ...over,
});
const LIST: IssueList = {
  issues: [
    issue('acme/app', 3, 'The export has the wrong week', { mine: true }),
    issue('acme/app', 12, 'It is slow with many rows', { author: 'anna' }),
    issue('acme/app', 9, 'Dark mode', { task: { id: 't', title: 'Dark mode' } }),
  ],
  unread: [],
  unconnected: [],
};

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
  openWorkspace('one', ['/srv/app'], { github: [APP] });
});

const issueItem = () => [...document.querySelectorAll('[role^="menuitem"]')].find((item) => wordsOf(item) === 'Issue…');
/** Begins with an issue, which is one of what a new task can have. */
async function fromIssue() {
  await press('Add option');
  await press('Issue…');
}
async function offersIssues() {
  await press('Add option');
  const there = !!issueItem();
  await press('Add option');
  return there;
}
const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const prompt = () => field('Prompt');
const search = () => field('Find an issue') as HTMLInputElement;
const rows = () => [...document.querySelectorAll('[role="option"]')].map((row) => [...row.children].map(wordsOf).join(' ').trim());
/** The box with this text beside it. */
const box = (text: string) => [...document.querySelectorAll('label')].find((l) => wordsOf(l) === text)!.querySelector<HTMLInputElement>('input')!;

/** A server with these issues, which reads any of them. */
function server<Call extends string>(list: Answer<'GET /issues'> = LIST, over?: Answers<Call>) {
  return serve({
    'GET /api/flows': [], 'GET /api/agents': [], 'POST /tasks': aTask({ id: 'n' }), 'GET /issues': list,
    'GET /issues/text': (_: never, url: URL) => {
      const called = url.searchParams.get('name') ?? /linear\.app\/.*\/(.*-\d+)$/.exec(url.searchParams.get('url')!)?.[1];
      if (called) {
        const about: TaskAbout = { kind: 'issue', tracker: 'linear', source: called.split('-')[0]!, id: called, title: 'The import stops', url: `${LINEAR}/${called}/words` };
        return { about, prompt: `Resolve the issue ${called}.` };
      }
      const [owner, name, , id] = url.searchParams.get('url')!.replace(`${HOST}/`, '').split('/');
      const about: TaskAbout = { kind: 'issue', source: `${owner}/${name}`, id, title: 'The export has the wrong week', url: url.searchParams.get('url')! };
      return { about, prompt: `Resolve the issue #${id} of ${owner}/${name}.` };
    },
  }, over);
}
const open = () => show(NewTaskDialog, { pinia, props: { open: true } });

describe('a task for an issue', () => {
  it('has the text of the issue, its title, and closes it', async () => {
    const s = server();
    await open();
    await fromIssue();
    expect(rows()).toEqual(['#3 The export has the wrong week Yours', '#12 It is slow with many rows anna', '#9 Dark mode Already a task']);
    await key(search(), 'Enter');
    expect(textIn(prompt())).toBe('Resolve the issue #3 of acme/app.');
    expect(rows()).toEqual([]);
    expect(control(/^#3 The export/).getAttribute('href')).toBe(`${APP}/issues/3`);
    // Such a task is one, and there is one issue for it.
    expect(says()).not.toContain('Split into');
    expect(await offersIssues()).toBe(false);

    await press('Add');
    expect(s.sent('POST /tasks')).toEqual([{
      prompt: 'Resolve the issue #3 of acme/app.', title: 'The export has the wrong week',
      about: { kind: 'issue', source: 'acme/app', id: '3', title: 'The export has the wrong week', url: `${APP}/issues/3`, closes: true },
    }]);
    expect(useNewTaskStore().untouched).toBe(true);
  });

  it('is one of what the field can add on a phone', async () => {
    windowIs(390);
    server();
    await open();
    await fromIssue();
    await key(search(), 'Enter');
    expect(textIn(prompt())).toBe('Resolve the issue #3 of acme/app.');
  });

  it('can leave the issue open, and can be for none again', async () => {
    const s = server();
    await open();
    await fill(prompt(), 'Look at the time zone first.');
    await fromIssue();
    await key(search(), 'Enter');
    expect(textIn(prompt())).toBe('Look at the time zone first.\n\nResolve the issue #3 of acme/app.');
    box('Close').click();
    await settle();
    expect(useNewTaskStore().form.about?.closes).toBe(false);

    await press('Remove issue');
    await press('Add');
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Look at the time zone first.\n\nResolve the issue #3 of acme/app.' }]);
  });

  it('finds an issue by its words, its author and its number', async () => {
    const s = server();
    await open();
    await fromIssue();
    await fill(search(), 'slow anna');
    expect(rows()).toEqual(['#12 It is slow with many rows anna']);
    await fill(search(), 'nothing like it');
    expect(rows()).toEqual([]);
    expect(says()).toContain('No matching issues.');
    // One that is closed, or that is not among the newest, is found by its number.
    await fill(search(), '#1');
    expect(rows()).toEqual(['#1 By number', '#12 It is slow with many rows anna']);
    await key(search(), 'Enter');
    expect(s.calls.find((c) => c.call === 'GET /issues/text')!.query).toEqual({ url: `${APP}/issues/1` });
  });

  it('names the repository when there are several, and says which could not be read', async () => {
    openWorkspace('one', ['/srv/app', '/srv/docs'], { github: [APP, DOCS] });
    server({ issues: [issue('acme/app', 3, 'The wrong week')], unread: [{ tracker: 'github', sources: ['acme/docs'], code: 'issues_forbidden', message: 'The app may not read issues.' }], unconnected: [] });
    await open();
    await fromIssue();
    expect(rows()).toEqual(['acme/app#3 The wrong week bob']);
    expect(says()).toContain('Issues from acme/docs could not be loaded. The app may not read issues.');
    await fill(search(), '3');
    expect(rows()).toEqual(['acme/app#3 The wrong week bob', 'acme/docs#3 By number']);
  });

  it('takes an address in place of itself, also from another repository', async () => {
    const s = server();
    await open();
    await fill(prompt(), `${HOST}/acme/ideas/issues/7#issuecomment-1`);
    await press('Import issue');
    expect(textIn(prompt())).toBe('Resolve the issue #7 of acme/ideas.');
    expect(control(/^acme\/ideas#7/)).toBeTruthy();
    // No commit of this workspace can close it.
    expect(says()).not.toContain('Close');
    await press('Add');
    expect((s.sent('POST /tasks')[0] as { about: TaskAbout }).about.closes).toBe(false);
  });

  it('does not take an address of somewhere else for one of an issue', async () => {
    server();
    await open();
    for (const text of ['https://example.com/acme/app/issues/7', `${APP}/pull/7`, `See ${APP}/issues/7`]) {
      await fill(prompt(), text);
      expect(await offersIssues(), text).toBe(true);
    }
  });

  it('says why an issue cannot be read, and keeps what was written', async () => {
    server(LIST, { 'GET /issues/text': new Refusal(404, 'GitHub has no such issue.', 'issue_not_found') });
    await open();
    await fill(prompt(), 'Greet');
    await fromIssue();
    await fill(search(), '404');
    await key(search(), 'Enter');
    expect(alerts()).toContain('The issue could not be loaded. GitHub has no such issue.');
    expect(textIn(prompt())).toBe('Greet');
    await fill(prompt(), `${APP}/issues/404`);
    await key(search(), 'Escape');
    await press('Import issue');
    expect(alerts()).toContain('The issue could not be loaded. GitHub has no such issue.');
  });

  it('says why there is no list', async () => {
    let answer: Refusal | IssueList = new Refusal(403, 'The app may not read issues.', 'issues_forbidden');
    server(() => answer);
    await open();
    await fromIssue();
    expect(alerts().join()).toContain('The issues could not be loaded. The app may not read issues.');
    answer = { issues: [], unread: [], unconnected: [] };
    await press('Retry');
    expect(says()).toContain('No open issues.');
  });

  it.each<[string, { github: string[]; linear?: boolean }, Partial<IssueList>, string, string[]]>([
    ['neither is connected', { github: [APP] }, { unconnected: ['github', 'linear'] }, '', ['github', 'linear']],
    ['only GitHub is', { github: [APP] }, { unconnected: ['linear'] }, 'No open issues.', ['linear']],
    ['only Linear is', { github: [APP], linear: true }, { unconnected: ['github'] }, 'No open issues.', ['github']],
    ['both are', { github: [APP], linear: true }, { unconnected: [] }, 'No open issues.', []],
    ['the key for Linear has ended', { github: [], linear: true }, {
      unread: [{ tracker: 'linear', sources: [], code: 'linear_connection_ended', message: 'Linear no longer accepts your key.' }], unconnected: ['linear'],
    }, 'Issues from Linear could not be loaded. Linear no longer accepts your key.', ['linear']],
  ])('offers to connect what is not connected, where nothing is found: %s', async (_, state, answer, text, offers) => {
    openWorkspace('one', ['/srv/app'], state);
    server({ issues: [], unread: [], unconnected: [], ...answer });
    await open();
    await fromIssue();
    const links = [...document.querySelectorAll('.search-list a')];
    expect(links.map((a) => [wordsOf(a), a.getAttribute('href')])).toEqual(offers.map((to) => [`Connect ${to === 'github' ? 'GitHub' : 'Linear'}`, `/settings?tab=${to}`]));
    expect([...document.querySelectorAll('.search-list p')].map(wordsOf).join(' ')).toBe(text);
  });

  it('offers no other tracker beside the issues of one, and does where none of them matches', async () => {
    server({ ...LIST, unconnected: ['linear'] });
    await open();
    await fromIssue();
    expect(rows()).toHaveLength(3);
    expect(() => control('Connect Linear')).toThrow();
    await fill(search(), 'the import');
    expect(says()).toContain('No matching issues.');
    expect(control('Connect Linear')).toBeTruthy();
  });

  it('is offered where there can be one', async () => {
    server();
    openWorkspace('one', ['/srv/app'], { github: [] });
    await open();
    expect(await offersIssues()).toBe(false);
    openWorkspace('one', ['/srv/app'], { github: [APP] });
    await settle();
    expect(await offersIssues()).toBe(true);
    openWorkspace('one', ['/srv/app'], { github: [], linear: true });
    await settle();
    expect(await offersIssues()).toBe(true);
    await fill(prompt(), 'One\n\nTwo');
    await press('Split into 2 tasks');
    await settle();
    expect(await offersIssues()).toBe(false);
    await fill(prompt(), 'One');
    expect(await offersIssues()).toBe(true);
  });

  it('can be for one of Linear, in the same list', async () => {
    openWorkspace('one', ['/srv/app'], { github: [APP], linear: true });
    const s = server({ issues: [inLinear('ENG-7', 'The import stops', { mine: true }), issue('acme/app', 12, 'It is slow'), inLinear('OPS-12', 'The disk is full')], unread: [], unconnected: [] });
    await open();
    await fromIssue();
    expect(rows()).toEqual(['ENG-7 The import stops Yours', '#12 It is slow bob', 'OPS-12 The disk is full bob']);
    await fill(search(), '12');
    expect(rows()).toEqual(['#12 It is slow bob', 'OPS-12 The disk is full bob']);
    // What is not in the list is found by its name, in letters of any size.
    await fill(search(), 'eng-12');
    expect(rows()).toEqual(['ENG-12 By name']);
    await fill(search(), `${LINEAR}/ENG-7/other-words`);
    expect(rows()).toEqual(['ENG-7 The import stops Yours']);
    // An issue of another workspace of Linear can have the same name.
    await fill(search(), 'https://linear.app/other/issue/eng-7');
    expect(rows()).toEqual(['ENG-7 By link']);
    await fill(search(), 'eng-7');
    await key(search(), 'Enter');
    expect(s.calls.find((c) => c.call === 'GET /issues/text')!.query).toEqual({ name: 'ENG-7' });
    expect(textIn(prompt())).toBe('Resolve the issue ENG-7.');
    expect(control(/^ENG-7 The import/).getAttribute('href')).toBe(`${LINEAR}/ENG-7/words`);
    expect(box('Close').checked).toBe(true);
  });

  it('takes an address of Linear where that is connected', async () => {
    const s = server();
    await open();
    await fill(prompt(), `${LINEAR}/ENG-7/the-import-stops`);
    expect(await offersIssues()).toBe(true);
    openWorkspace('one', ['/srv/app'], { github: [], linear: true });
    await settle();
    await press('Import issue');
    expect(textIn(prompt())).toBe('Resolve the issue ENG-7.');
    expect(s.calls.find((c) => c.call === 'GET /issues/text')!.query).toEqual({ url: `${LINEAR}/ENG-7` });
  });

  it('shows the issues of one tracker when the other cannot be read', async () => {
    openWorkspace('one', ['/srv/app'], { github: [APP], linear: true });
    server({ issues: [issue('acme/app', 12, 'It is slow')], unread: [{ tracker: 'linear', sources: [], code: 'linear_connection_ended', message: 'Linear no longer accepts your key.' }], unconnected: ['linear'] });
    await open();
    await fromIssue();
    expect(rows()).toEqual(['#12 It is slow bob']);
    expect(says()).toContain('Issues from Linear could not be loaded. Linear no longer accepts your key.');
  });

  it('stays with its issue when the page is loaded again, and with its workspace', async () => {
    server();
    await open();
    await fromIssue();
    await key(search(), 'Enter');
    pinia = stores();
    openWorkspace('one', ['/srv/app'], { github: [APP] });
    document.body.replaceChildren();
    await open();
    expect(control(/^#3 The export/)).toBeTruthy();
    openWorkspace('two', ['/srv/web'], { github: [DOCS] });
    await settle();
    expect(says()).not.toContain('The export');
    openWorkspace('one', ['/srv/app'], { github: [APP] });
    await settle();
    expect(control(/^#3 The export/)).toBeTruthy();
    await press('Clear');
    expect(localStorage.length).toBe(0);
  });

  it('can still be for none, or leave the issue open, while it is in the backlog', async () => {
    const about: TaskAbout = { kind: 'issue', source: 'acme/app', id: '3', title: 'The wrong week', url: `${APP}/issues/3`, closes: true };
    const s = serve({ 'GET /api/flows': [], 'GET /api/agents': [], 'PATCH /tasks/t': aTask({ id: 't' }) });
    await show(EditTaskDialog, { pinia, props: { task: aTask({ id: 't', prompt: 'Greet', about }) } });
    box('Close').click();
    await settle();
    await press('Save');
    await press('Remove issue');
    await press('Save');
    expect(s.sent('PATCH /tasks/t')).toEqual([{ about: { ...about, closes: false } }, { about: null }]);
  });
});
