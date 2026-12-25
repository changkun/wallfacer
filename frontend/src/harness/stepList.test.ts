import { describe, expect, it } from 'vitest';
import { press, show, stores } from '../../tests/page';
import type { ActivityRow } from './claudeOutput';
import StepList from './StepList.vue';

const FOLDERS = ['/work/app'];
const draw = (rows: ActivityRow[], props: Record<string, unknown> = {}) =>
  show(StepList, { pinia: stores(), props: { rows, folders: FOLDERS, ...props } });

describe('the steps of an agent', () => {
  it('name a file once, from the folder of the workspace on, and open it', async () => {
    const opened: unknown[] = [];
    const path = '/work/app/internal/auth/token.go';
    const { host } = await draw([{ kind: 'tool', label: 'Read', summary: 'token.go', preview: path, path, detail: '{}' }], { opens: true, onOpen: (f: unknown) => opened.push(f) });
    expect(host.querySelector('summary')!.textContent!.trim()).toBe('Readinternal/auth/token.go');
    await press('internal/auth/token.go');
    expect(opened).toEqual([{ folder: '/work/app', path, label: 'internal/auth/token.go' }]);
    expect(host.querySelector('details')!.open).toBe(false);
  });

  it('only name a file where there is nothing to open it with', async () => {
    const { host } = await draw([{ kind: 'tool', label: 'Read', summary: 'a.go', path: '/work/app/cmd/a.go' }]);
    expect(host.textContent).toContain('cmd/a.go');
    expect(host.querySelector('button')).toBeNull();
  });

  it('show a file outside the workspace by its name', async () => {
    const { host } = await draw([{ kind: 'tool', label: 'Read', summary: 'hosts', preview: '/etc/hosts', path: '/etc/hosts' }]);
    expect(host.textContent).toContain('hosts');
    expect(host.querySelector('button')).toBeNull();
    expect(host.querySelector('[title="/etc/hosts"]')).not.toBeNull();
  });

  it('say what went wrong at once, and show the command under what it is for', async () => {
    const { host } = await draw([
      { kind: 'tool', label: 'Bash', summary: 'Run the tests', preview: 'go test ./...' },
      { kind: 'tool_result', label: 'error', summary: 'exit 1', detail: 'exit 1: no such package', defaultOpen: true },
    ]);
    expect(host.querySelector('code')!.textContent).toBe('go test ./...');
    // A narrow window cuts it off.
    expect(host.querySelector('code')!.title).toBe('go test ./...');
    expect(host.textContent).toContain('Problem');
    expect(host.querySelector('details')!.open).toBe(true);
  });
});
