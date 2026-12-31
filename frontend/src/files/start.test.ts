// The page that Files begins at: what tasks changed last.
import { beforeEach, expect, it, vi } from 'vitest';
import { h } from 'vue';
import type { TouchedFile } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import Topbar from '../shell/Topbar.vue';
import { alerts, field, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../tests/page';
import FilesPage from './FilesPage.vue';

let pinia: ReturnType<typeof stores>;
let touched: TouchedFile[];
const by = (id: string, title: string, ...paths: string[]): TouchedFile[] => paths.map((path) => ({ folder: '/w/app', path, at: '2026-01-02T10:00:00Z', task: { id, title } }));

beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app']);
  touched = [...by('t1', 'Months in the report', 'src/months.ts', 'src/months.test.ts', 'docs/report.md', 'README.md'), ...by('t2', 'Hours', 'src/hours.ts')];
});

function open<Call extends string>(at = '/files', more?: Answers<Call>) {
  serve({
    'GET /pages': { pages: [] }, 'GET /files/touched': () => touched, 'GET /files': { files: [] }, 'GET /comments': { threads: [] }, 'GET /git/status': [],
    'GET /explorer/tree': [{ name: 'main.go', type: 'file', modified: '' }],
    'GET /explorer/file': () => new Response('text', { headers: { 'Content-Type': 'text/plain', ETag: '"1"' } }),
  }, more);
  return show({ render: () => [h(Topbar), h(FilesPage)] }, { pinia, at });
}
const section = (name: string) => [...document.querySelectorAll('section')].find((s) => textsIn(s.querySelector('h2') ?? s) === name);
const start = () => document.querySelector('.files-start');

it('shows the files that tasks changed last, each below its task', async () => {
  const { router } = await open();
  const works = [...section('Changed')!.querySelectorAll('.touched__work')];
  expect(works.map((w) => [textsIn(w.querySelector('h3 a')!), [...w.querySelectorAll('button')].map(textsIn)])).toEqual([
    ['Months in the report', ['months.ts src', 'months.test.ts src', 'report.md docs']], ['Hours', ['hours.ts src']],
  ]);
  await press('More', section('Changed'));
  expect(textsIn(section('Changed')!)).toContain('README.md');
  await press(/^hours\.ts/);
  expect(router.currentRoute.value.query.file).toBe('/w/app/src/hours.ts');
  router.back();
  await settle();
  expect(start()).not.toBeNull(); // the way back leads here again
  await press('Hours');
  expect(router.currentRoute.value.query).toEqual({ task: 't2' });
});

it('names the folder of a file where the workspace has several', async () => {
  openWorkspace('one', ['/w/app', '/w/lib']);
  await open();
  expect(textsIn(section('Changed')!)).toContain('hours.ts app/src');
});

it('says what comes here while there is nothing, and why something could not be loaded', async () => {
  touched = [];
  await open();
  expect(textsIn(start()!)).toBe('What tasks change appears here.');
  document.body.replaceChildren();
  pinia = stores();
  openWorkspace('one', ['/w/app']);
  await open('/files', { 'GET /files/touched': new Refusal(500, 'git is not there.') });
  expect(alerts()).toEqual(['The changes of tasks could not be loaded. git is not there.Retry']);
  expect(textsIn(start()!)).not.toContain('appears here');
});

it('follows what tasks do while it is open', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  try {
    await open();
    touched = by('t3', 'Days', 'src/days.ts');
    vi.advanceTimersByTime(15_000);
    await settle();
    expect(textsIn(section('Changed')!)).toContain('Days');
  } finally {
    vi.useRealTimers();
  }
});

it('has one menu for what is new: an artifact is begun in the chat, a file is named in the list', async () => {
  await open();
  await press('New');
  await press(/^Artifact/, document.querySelector('[role="menu"]')!);
  expect(useChatWindowStore().begun?.text).toBe('Make a web page that shows ');
  await press('New');
  await press('File', document.querySelector('[role="menu"]')!);
  expect(field('File name')).toBe(document.activeElement);
});
