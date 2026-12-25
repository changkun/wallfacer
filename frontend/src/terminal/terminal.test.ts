// The panel of the terminal in the frame of the page. Its shells belong to the
// workspace in which they were opened.
import { beforeEach, expect, it, vi } from 'vitest';
import { control, openWorkspace, settle, show, stores } from '../../tests/page';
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
  onopen?: () => void;
  onmessage?: (e: { data: unknown }) => void;
  onclose?: (e: { code: number }) => void;
  constructor(public url: string) { Shells.all.push(this); }
  send() {}
  close() { this.readyState = 3; }
  prints(text: string) {
    this.onmessage?.({ data: JSON.stringify({ type: 'sessions', sessions: [{ id: 's', active: true }] }) });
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
async function go(id: string) {
  openWorkspace(id, [`/srv/${id}`]);
  await vi.waitFor(() => { if (!Shells.of(id).length) throw new Error('not connected'); });
  await settle();
}

it('has shells of its own in every workspace, which go on while another one is shown', async () => {
  useDockStore().openTerminal();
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

it('ends the connection to a workspace that is deleted', async () => {
  useDockStore().openTerminal();
  await show(DockWorkspace, { pinia });
  await go('one');
  await go('two');
  useWorkspacesStore().workspaces = [{ id: 'two', name: '', folders: ['/srv/two'] } as Workspace];
  await settle();
  expect([Shells.of('one')[0].readyState, Shells.of('two')[0].readyState]).toEqual([3, 1]);
});

it('is not there while no workspace is open, and comes with one', async () => {
  openWorkspace('');
  useDockStore().openTerminal();
  await show(DockWorkspace, { pinia });
  expect(screen()).toEqual([]);
  expect(Shells.all).toEqual([]);
  await go('one');
  expect(control('New shell')).toBeTruthy();
  expect(screen()).toHaveLength(1);
});
