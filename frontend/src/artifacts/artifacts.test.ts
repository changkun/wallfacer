import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ArtifactInfo } from '../api/types';
import { Refusal, alerts, control, press, serve, settle, show, stores } from '../../tests/page';
import { useConfigStore } from '../stores/config';
import ArtifactsView from './ArtifactsView.vue';

// The frame has nothing to load here.
Object.assign((window as unknown as { happyDOM: { settings: object } }).happyDOM.settings, { disableIframePageLoading: true });

let pinia: ReturnType<typeof stores>;
let files: ArtifactInfo[] | Refusal | null;
const file = (path: string, modified = '2026-01-02T10:00:00Z'): ArtifactInfo => ({ name: path.split('/').at(-1)!, path, url: `/artifact/TICKET/${path}`, size: 2048, modified });

beforeEach(() => {
  pinia = stores();
  useConfigStore().server = { workspaces: ['/w/app', '/w/lib'], workspace_id: 'one' } as never;
  files = [file('style.css'), file('deck.html'), file('report/index.html')];
  serve({ 'GET /api/artifacts': () => (files instanceof Refusal ? files : { artifacts: files }) });
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => { vi.useRealTimers(); });

const at = (address = '/artifacts') => show(ArtifactsView, { pinia, at: address });
const frame = () => document.querySelector('iframe');
const later = async () => { vi.advanceTimersByTime(5000); await settle(); };
const says = () => document.body.textContent!.replace(/\s+/g, ' ');

describe('the artifacts', () => {
  it('open with the newest page, and the address names it', async () => {
    const { router } = await at();
    expect(frame()!.getAttribute('src')).toBe('/artifact/TICKET/deck.html');
    expect(router.currentRoute.value.query.file).toBe('deck.html');
    expect(says()).toContain('Web pages from the folder app/artifacts');
  });

  it('open without the key of the server and without the rights of the console', async () => {
    window.__WALLFACER__ = { mode: 'local', serverApiKey: 'k3', version: '' };
    try {
      await at();
      expect(document.documentElement.outerHTML).not.toContain('k3');
      expect(frame()!.getAttribute('sandbox')!.split(' ')).toContain('allow-scripts');
      expect(frame()!.getAttribute('sandbox')).not.toContain('allow-same-origin');
    } finally {
      delete window.__WALLFACER__;
    }
  });

  it('list the pages before the files they are made of, with size and age', async () => {
    await at();
    await press('Artifact');
    const options = [...document.querySelectorAll('[role="option"]')].map((o) => o.textContent!.replace(/\s+/g, ' ').trim());
    expect(options.map((o) => o.split(' ')[0])).toEqual(['deck.html', 'report/index.html', 'style.css'].map((o) => expect.stringContaining(o)));
    expect(options[0]).toContain('2 KB');
    await press(/^report/, document.querySelector('[role="listbox"]')!);
    expect(frame()!.title).toBe('report/index.html');
    expect(control(/^Open in a new tab/).getAttribute('href')).toBe('/artifact/TICKET/report/index.html');
  });

  it('keep the open one when the list cannot be loaded again', async () => {
    await at('/artifacts?file=report/index.html');
    const before = frame();
    files = new Refusal(500, 'The disk is gone.');
    await later();
    expect(alerts()[0]).toContain('The list of artifacts could not be loaded. The disk is gone.');
    expect(frame()).toBe(before);
  });

  it('show new files by themselves, without leaving the open one', async () => {
    await at();
    const before = frame();
    files = [file('new.html'), ...(files as ArtifactInfo[])];
    await later();
    expect(frame()).toBe(before);
    await press('Artifact');
    expect(document.querySelector('[role="listbox"]')!.textContent).toContain('new.html');
  });

  it('offer the new version of the open one', async () => {
    await at();
    const before = frame();
    files = [file('deck.html', '2026-01-02T11:00:00Z')];
    await later();
    expect(frame()).toBe(before);
    await press('Show the new version');
    expect(frame()).not.toBe(before);
    expect(says()).not.toContain('This file was changed');
  });

  it('say what they are when there is none, and show the first one that comes', async () => {
    files = null;
    await at();
    expect(says()).toContain('No artifacts yet');
    files = [file('first.html')];
    await later();
    expect(frame()!.title).toBe('first.html');
  });

  it('say why they cannot be loaded, and not that there is none', async () => {
    files = new Refusal(500, 'The disk is gone.');
    await at();
    expect(alerts()[0]).toContain('The disk is gone.');
    expect(says()).not.toContain('No artifacts yet');
  });

  it('say that the file of a link is not there', async () => {
    await at('/artifacts?file=gone.html');
    expect(says()).toContain('There is no file gone.html in app/artifacts.');
    expect(frame()).toBeNull();
  });

  it('say that the open one was removed, and still show it', async () => {
    await at();
    files = [file('other.html')];
    await later();
    expect(says()).toContain('There is no file deck.html in app/artifacts any more.');
    expect(frame()!.title).toBe('deck.html');
  });

  it('are those of the workspace that is open', async () => {
    const { router } = await at('/artifacts?file=deck.html');
    files = [file('theirs.html')];
    useConfigStore().server = { workspaces: ['/w/other'], workspace_id: 'two' } as never;
    await settle();
    expect(router.currentRoute.value.query.file).toBe('theirs.html');
    expect(frame()!.title).toBe('theirs.html');
  });
});
