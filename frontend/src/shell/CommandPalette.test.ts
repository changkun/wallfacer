import { beforeEach, describe, expect, it } from 'vitest';
import type { Task } from '../api/types';
import { useAgentStore } from '../chat/agentSession';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useDockStore } from '../terminal/dock';
import { Refusal, alerts, fill, key, press, serve, settle, show, stores } from '../../tests/page';
import CommandPalette from './CommandPalette.vue';

const task = (id: string, title: string, status: string, day: number, rest: Partial<Task> = {}) => ({
  id, title, status, prompt: `do ${id}`, turns: 1, created_at: `2026-09-0${day}T10:00:00Z`, updated_at: `2026-09-0${day}T10:00:00Z`, ...rest,
}) as Task;

let pinia: ReturnType<typeof stores>;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  pinia = stores();
  server = serve({
    'GET /api/tasks/search': [],
    'GET /api/docs-search': [],
    'POST /api/tasks/bbbbbbbb/sync': {},
  });
  useTaskStore().setTasks([
    task('aaaaaaaa', 'Ship the sheet', 'backlog', 4),
    task('bbbbbbbb', 'Fix the rail', 'waiting', 5, { worktree_paths: { '/srv/app': '/w/app' } }),
  ]);
  useAgentStore().tree = [{ path: 'specs/a.md', spec: { title: 'Alpha', status: 'drafted' } }] as never;
});

async function open() {
  const page = await show(CommandPalette, { pinia });
  useUiStore().showPalette = true;
  await settle();
  return page;
}
const field = () => document.querySelector<HTMLInputElement>('[role="combobox"]')!;
const titles = () => [...document.querySelectorAll('.palette-title')].map((e) => e.textContent);
const selected = () => document.querySelector('[aria-selected="true"] .palette-title')?.textContent;

describe('the search', () => {
  it('starts with the latest tasks and every command, and the field has the focus', async () => {
    await open();
    expect(titles().slice(0, 2)).toEqual(['Fix the rail', 'Ship the sheet']);
    expect(titles()).toContain('New workspace');
    expect(selected()).toBe('Fix the rail');
    expect(document.activeElement).toBe(field());
    expect(document.getElementById(field().getAttribute('aria-activedescendant')!)?.textContent).toContain('Fix the rail');
  });

  it('goes through the rows with the arrows, round the ends', async () => {
    await open();
    await key(field(), 'ArrowDown');
    expect(selected()).toBe('Ship the sheet');
    await key(field(), 'ArrowUp');
    await key(field(), 'ArrowUp');
    expect(selected()).toBe('Keyboard shortcuts');
  });

  it('opens the task on Enter', async () => {
    const { router } = await open();
    await key(field(), 'Enter');
    expect(router.currentRoute.value.fullPath).toBe('/board?task=bbbbbbbb');
    expect(document.querySelector('.palette')).toBeNull();
  });

  it('leaves Enter to the input method while a word is composed', async () => {
    const { router } = await open();
    await key(field(), 'Enter', { isComposing: true });
    expect(router.currentRoute.value.fullPath).toBe('/board');
  });

  it('finds commands, and runs them', async () => {
    await open();
    await fill(field(), 'termin');
    expect(selected()).toBe('Open the terminal');
    await key(field(), 'Enter');
    expect(useDockStore().terminalOpen).toBe(true);
  });

  it('syncs the selected task, not the workspace', async () => {
    await open();
    await press('Sync');
    expect(server.calls.map((c) => c.call)).toContain('POST /api/tasks/bbbbbbbb/sync');
  });

  it('says what was not searched when the server does not answer', async () => {
    serve({ 'GET /api/tasks/search': new Refusal(500, 'broken'), 'GET /api/docs-search': [] });
    await open();
    await fill(field(), 'rail');
    await new Promise((r) => { setTimeout(r, 250); });
    await settle();
    expect(alerts()).toEqual([expect.stringContaining('were not searched')]);
    expect(titles()).toContain('Fix the rail');
  });

  it('starts with the text another screen hands it', async () => {
    await show(CommandPalette, { pinia });
    useUiStore().openPaletteWith('alpha');
    await settle();
    expect(field().value).toBe('alpha');
    expect(titles()).toEqual(['Alpha']);
  });
});
