// The shell of the demo, which has no program behind it.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ShellSocket } from './shell';

let shell: ShellSocket;
let shown = '';
let told: { type: string; sessions: { id: string; active: boolean }[] }[] = [];
const type = (keys: string) => shell.send(JSON.stringify({ type: 'input', data: btoa(keys) }));

beforeEach(() => {
  vi.useFakeTimers();
  [shown, told] = ['', []];
  shell = new ShellSocket();
  shell.onmessage = ({ data }) => { if (typeof data === 'string') told.push(JSON.parse(data)); else shown += new TextDecoder().decode(data); };
  vi.advanceTimersByTime(1);
});
afterEach(() => { vi.useRealTimers(); });

it('shows what is typed, and what a command says, line after line', () => {
  type('go testt\x7f ./...\r');
  expect(shown).toBe('agentlog % go testt\b \b ./...\r\n');
  vi.advanceTimersByTime(300);
  expect(shown).not.toContain('agentlog/internal/report');
  vi.advanceTimersByTime(3000);
  expect(shown).toContain('agentlog/internal/report\t0.031s\r\nagentlog % ');
});
it('stops a command, and names those it knows', () => {
  type('make test\r');
  type('\x03');
  vi.advanceTimersByTime(5000);
  expect(shown).toBe('agentlog % make test\r\n^C\r\nagentlog % ');
  type('rm -rf /\r');
  vi.advanceTimersByTime(1000);
  expect(shown).toContain('The demo knows only these commands: go test ./..., make test, git status, ls');
});
it('has several shells, and closes with the last one', () => {
  const closed = vi.fn();
  shell.onclose = closed;
  shell.send(JSON.stringify({ type: 'create_session' }));
  const [first, second] = told.at(-1)!.sessions;
  expect(second.active).toBe(true);
  shell.send(JSON.stringify({ type: 'close_session', session: second.id }));
  expect(told.at(-1)!.sessions).toEqual([expect.objectContaining({ id: first.id, active: true })]);
  shell.send(JSON.stringify({ type: 'close_session', session: first.id }));
  expect(closed).toHaveBeenCalledOnce();
});
