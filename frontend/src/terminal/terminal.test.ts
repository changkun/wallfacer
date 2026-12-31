// The panel of the terminal in the frame of the page. Its shells belong to the
// workspace in which they were opened.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { control, key, openWorkspace, press, settle, show, stores } from '../../tests/page';
import { useWorkspacesStore } from '../stores/workspaces';
import type { Workspace } from '../api/types';
import DockWorkspace from './DockWorkspace.vue';
import { useDockStore } from './dock';

vi.mock('@xterm/xterm/css/xterm.css', () => ({}));
vi.mock('@xterm/addon-fit', () => ({ FitAddon: class { fit() {} } }));
vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    cols = 80; rows = 24; options = {};
    private screen = document.createElement('pre');
    open(into: HTMLElement) { into.append(this.screen); }
    write(data: Uint8Array | string) { this.screen.textContent += typeof data === 'string' ? data : new TextDecoder().decode(data); }
    clear() { this.screen.textContent = ''; }
    reset() { this.clear(); }
    loadAddon() {} onData() {} onResize() {} attachCustomKeyEventHandler() {} focus() {} dispose() {}
  },
}));

class Shells {
  static OPEN = 1;
  static all: Shells[] = [];
  static of = (workspace: string) => Shells.all.filter((s) => s.url.includes(`/api/o/local/w/${workspace}/terminal/ws?`));
  readyState = 1;
  sent: unknown[] = [];
  onopen?: () => void;
  onmessage?: (e: { data: unknown }) => void;
  onclose?: (e: { code: number }) => void;
  constructor(public url: string) { Shells.all.push(this); }
  send(text: string) { this.sent.push(JSON.parse(text)); }
  close() { this.readyState = 3; }
  lists(...cwds: string[]) {
    this.onmessage?.({ data: JSON.stringify({ type: 'sessions', sessions: cwds.map((cwd, i) => ({ id: `s${i}`, cwd, active: i === 0 })) }) });
  }
  prints(text: string) {
    this.lists('/srv/one');
    this.onmessage?.({ data: new TextEncoder().encode(text).buffer });
  }
}

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  Shells.all = [];
  vi.stubGlobal('WebSocket', Shells);
});
/** What is written in the terminal that can be seen. */
const screen = () => [...document.querySelectorAll<HTMLElement>('[aria-label="Terminal"]')].filter((p) => p.style.display !== 'none').map((p) => p.querySelector('pre')?.textContent);
const tabs = () => [...document.querySelectorAll('.terminal-tab__name')].map((tab) => [...tab.childNodes].filter((part) => part.nodeType !== Node.COMMENT_NODE).map((part) => part.textContent!.trim()).join(' '));
async function go(id: string, folders = [`/srv/${id}`]) {
  openWorkspace(id, folders);
  await vi.waitFor(() => { if (!Shells.of(id).length) throw new Error('not connected'); });
  await settle();
}

it('has shells of its own in every workspace, which go on while another one is shown', async () => {
  useDockStore().openPanel('terminal');
  await show(DockWorkspace, { pinia });
  await go('one');
  Shells.of('one')[0].prints('in one');
  await go('two');
  Shells.of('two')[0].prints('in two');
  expect(screen()).toEqual(['in two']);
  Shells.of('one')[0].prints(', and on');
  await go('one');
  expect(screen()).toEqual(['in one, and on']);
  expect(Shells.all).toHaveLength(2);
});

it('opens a shell in the folder that is chosen, and shows where each one is', async () => {
  useDockStore().openPanel('terminal');
  await show(DockWorkspace, { pinia });
  await go('one', ['/srv/app', '/srv/server']);
  await press('New shell');
  await press('server');
  expect(Shells.of('one')[0].sent.at(-1)).toEqual({ type: 'create_session', cwd: '/srv/server' });
  Shells.of('one')[0].lists('/srv/app', '/srv/server');
  await settle();
  expect(tabs()).toEqual(['Shell 1 app', 'Shell 2 server']);
});

it('asks for no folder in a workspace that has one', async () => {
  useDockStore().openPanel('terminal');
  await show(DockWorkspace, { pinia });
  await go('one');
  await press('New shell');
  expect(Shells.of('one')[0].sent.at(-1)).toEqual({ type: 'create_session' });
  Shells.of('one')[0].lists('/srv/one', '/srv/one');
  await settle();
  expect(tabs()).toEqual(['Shell 1', 'Shell 2']);
});

it('ends the connection to a workspace that is deleted', async () => {
  useDockStore().openPanel('terminal');
  await show(DockWorkspace, { pinia });
  await go('one');
  await go('two');
  useWorkspacesStore().workspaces = [{ id: 'two', name: '', folders: ['/srv/two'] } as Workspace];
  await settle();
  expect([Shells.of('one')[0].readyState, Shells.of('two')[0].readyState]).toEqual([3, 1]);
});

it('is not there while no workspace is open, and comes with one', async () => {
  openWorkspace('');
  useDockStore().openPanel('terminal');
  await show(DockWorkspace, { pinia });
  expect(screen()).toEqual([]);
  expect(Shells.all).toEqual([]);
  await go('one');
  expect(control('New shell')).toBeTruthy();
  expect(screen()).toHaveLength(1);
});

it('shows no empty side where an earlier version had the files', async () => {
  localStorage.setItem('wallfacer-dock-layout-v1', JSON.stringify({
    regions: { left: { kind: 'group', id: 'g1', tabs: ['explorer'], active: 'explorer' } }, sizes: { left: 320 }, maximized: null, version: 1,
  }));
  await show(DockWorkspace, { pinia });
  expect(document.querySelector('[role="separator"]')).toBeNull();
});

describe('its size and place', () => {
  beforeEach(async () => {
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, width: 1000, height: 1000 } as DOMRect);
    useDockStore().openPanel('terminal');
    await show(DockWorkspace, { pinia });
    await go('one');
  });
  afterEach(() => { vi.restoreAllMocks(); });
  const edge = () => document.querySelector<HTMLElement>('[role="separator"]')!;
  const size = () => { const { width, height } = document.querySelector<HTMLElement>('.dock-region')!.style; return width || height; };
  async function finger(on: EventTarget, name: string, clientX: number, clientY: number) {
    on.dispatchEvent(new PointerEvent(name, { clientX, clientY, pointerType: 'touch', bubbles: true }));
    await settle();
  }

  it('is as high as a finger pulls it, within its limits, and stays so', async () => {
    await finger(edge(), 'pointerdown', 0, 500);
    await finger(window, 'pointermove', 0, 440);
    expect(size()).toBe('320px');
    await finger(window, 'pointermove', 0, 900);
    expect(size()).toBe('120px');
    await finger(window, 'pointermove', 0, 460);
    await finger(window, 'pointerup', 0, 460);
    await finger(window, 'pointermove', 0, 100);
    expect(size()).toBe('300px');
    expect(JSON.parse(localStorage.getItem('wallfacer-dock-layout-v1')!).sizes).toEqual({ bottom: 300 });
    edge().dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await settle();
    expect(size()).toBe('260px');
  });

  it.each([
    ['bottom', 'horizontal', 'ArrowUp', 'ArrowRight'], ['top', 'horizontal', 'ArrowDown', 'ArrowLeft'],
    ['left', 'vertical', 'ArrowRight', 'ArrowUp'], ['right', 'vertical', 'ArrowLeft', 'ArrowDown'],
  ] as const)('grows at the %s with the arrow key that points away from its side', async (region, lies, larger, other) => {
    useDockStore().dockTo('terminal', region);
    await settle();
    expect(edge().getAttribute('aria-orientation')).toBe(lies);
    expect(edge().tabIndex).toBe(0);
    const from = Number(edge().getAttribute('aria-valuenow'));
    await key(edge(), larger);
    await key(edge(), other);
    expect(edge().getAttribute('aria-valuenow')).toBe(String(from + 20));
    expect(size()).toBe(`${from + 20}px`);
    expect(useDockStore().sizeOf(region)).toBe(from + 20);
  });

  it('goes to the side where a finger lets go of its bar, and nowhere when the browser takes the finger', async () => {
    const bar = () => control('New shell').closest<HTMLElement>('.terminal-tab-bar')!;
    await finger(bar(), 'pointerdown', 500, 500);
    await finger(window, 'pointermove', 502, 502);
    await finger(window, 'pointermove', 950, 500);
    await finger(window, 'pointercancel', 950, 500);
    expect(useDockStore().regionOf('terminal')).toBe('bottom');
    await finger(bar(), 'pointerdown', 500, 500);
    await finger(window, 'pointermove', 950, 500);
    await finger(window, 'pointerup', 950, 500);
    expect(useDockStore().regionOf('terminal')).toBe('right');
  });
});
