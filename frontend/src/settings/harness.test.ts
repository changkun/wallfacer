import { afterEach, expect, it, vi } from 'vitest';
import { h, ref } from 'vue';
import type { ServerConfig } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import { alerts, control, fill, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import HarnessTab from './HarnessTab.vue';

const ENV = {
  secret_store: 'file', oauth_token: '', api_key: 'sk-a...1234', base_url: '', openai_api_key: '', openai_base_url: '', cursor_api_key: '',
  default_model: 'claude-opus-5', title_model: '', codex_default_model: '', codex_title_model: '', default_sandbox: '',
  sandbox_by_activity: { testing: 'codex' },
};
const SANDBOXES = ['claude', 'codex', 'cursor', 'opencode', 'pi', 'topos'];

async function open(answers: Record<string, unknown> = {}, over: Record<string, unknown> = {}) {
  const env: Record<string, unknown> = { ...ENV, ...over };
  const config = { sandboxes: SANDBOXES, sandbox_usable: { codex: false }, sandbox_reasons: { codex: 'Codex has no key.' }, toolless: ['claude', 'pi', 'topos'], default_sandbox: 'claude' };
  const server = serve({
    'GET /api/env': () => ({ ...env }),
    'PUT /api/env': (body: Record<string, unknown>) => { Object.assign(env, body); },
    'GET /api/config': config,
    ...answers,
  });
  const pinia = stores();
  useConfigStore().server = config as unknown as ServerConfig;
  const page = await show(HarnessTab, { pinia, at: '/settings?tab=harness' });
  return { ...page, server, env, saved: () => server.sent('PUT /api/env') };
}
const card = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
function field(harness: string, label: string) {
  const row = [...card(harness).querySelectorAll('label')].find((l) => l.textContent!.trim().startsWith(label))!;
  return row.querySelector('input')!;
}
const text = (el: Element) => el.textContent!.replace(/\s+/g, ' ').trim();

afterEach(() => vi.useRealTimers());

it('has a card for every harness and says why one cannot be used', async () => {
  await open();
  for (const name of ['Claude Code', 'Codex', 'Cursor', 'OpenCode', 'Pi', 'Topos']) expect(card(name)).toBeTruthy();
  expect(text(card('Codex'))).toContain('Not ready');
  expect(text(card('Codex'))).toContain('Codex has no key.');
  expect(text(card('Topos'))).not.toContain('Not ready');
});

it('says which harnesses can read files while they write up a note', async () => {
  await open();
  const reading = ['Claude Code', 'Codex', 'Cursor', 'OpenCode', 'Pi', 'Topos'].filter((name) => text(card(name)).includes('can read files on this computer'));
  expect(reading).toEqual(['Codex', 'Cursor', 'OpenCode']);
});

it('sends only what was changed', async () => {
  const { saved } = await open();
  await fill(field('Claude Code', 'Model'), 'claude-sonnet-5');
  await fill(field('Claude Code', 'Anthropic API key'), ' sk-new ');
  await press('Save Claude Code');
  expect(saved()).toEqual([{ api_key: 'sk-new', default_model: 'claude-sonnet-5' }]);
  expect(() => control('Save Claude Code')).toThrow();
  // The key is not kept on the page.
  expect(field('Claude Code', 'Anthropic API key').value).toBe('');
});

it('takes a model away with an empty field, and leaves a stored key alone', async () => {
  const { saved } = await open();
  await fill(field('Claude Code', 'Anthropic API key'), 'x');
  await fill(field('Claude Code', 'Anthropic API key'), '');
  await fill(field('Claude Code', 'Model'), '');
  await press('Save Claude Code');
  expect(saved()).toEqual([{ default_model: '' }]);
});

it('keeps what is typed in one card while another is saved', async () => {
  const { saved } = await open();
  await fill(field('Cursor', 'Cursor API key'), 'key-1');
  await fill(field('Claude Code', 'Model'), 'claude-sonnet-5');
  await press('Save Claude Code');
  expect(saved()).toEqual([{ default_model: 'claude-sonnet-5' }]);
  expect(field('Cursor', 'Cursor API key').value).toBe('key-1');
});

it.each([
  ['Model', 'not a model!!', 'The name of a model has no spaces.'],
  ['Address of the API', 'http://example.com', 'Enter an address that starts with https://.'],
])('refuses %s "%s" beside the field', async (label, typed, says) => {
  await open();
  await fill(field('Claude Code', label), typed);
  expect(alerts()).toEqual([says]);
  expect((control('Save Claude Code') as HTMLButtonElement).disabled).toBe(true);
  await press('Discard the changes to Claude Code');
  expect(alerts()).toEqual([]);
});

it('says why saving failed and keeps what was typed', async () => {
  await open({ 'PUT /api/env': new Refusal(500, 'The keyring is locked.') });
  await fill(field('Cursor', 'Cursor API key'), 'key-1');
  await press('Save Cursor');
  expect(alerts()).toEqual(['The changes were not saved. The keyring is locked.']);
  expect(field('Cursor', 'Cursor API key').value).toBe('key-1');
});

it('tests with what is typed, before it is saved', async () => {
  const { server, saved } = await open({
    'POST /api/env/test': (body: { sandbox: string }) => (body.sandbox === 'claude'
      ? { sandbox: 'claude', status: 'done', last_test_result: 'pass', result: 'PASS' }
      : { sandbox: 'cursor', status: 'failed', result: 'The command cursor-agent was not found.' }),
  });
  await fill(field('Claude Code', 'Model'), 'claude-sonnet-5');
  await press('Test Claude Code');
  await press('Test Cursor');
  expect(server.sent('POST /api/env/test')).toEqual([{ sandbox: 'claude', default_model: 'claude-sonnet-5' }, { sandbox: 'cursor' }]);
  expect(text(card('Claude Code'))).toContain('It works.');
  expect(alerts()).toEqual(['The test failed. The command cursor-agent was not found.']);
  expect(saved()).toEqual([]);
});

it('takes the result of a test away once something else is typed or discarded', async () => {
  await open({ 'POST /api/env/test': { sandbox: 'claude', status: 'done', result: 'PASS' } });
  await press('Test Claude Code');
  expect(text(card('Claude Code'))).toContain('It works.');
  await fill(field('Claude Code', 'Anthropic API key'), 'sk-other');
  expect(text(card('Claude Code'))).not.toContain('It works.');
  await press('Test Claude Code');
  expect(text(card('Claude Code'))).toContain('It works.');
  await press('Discard the changes to Claude Code');
  expect(text(card('Claude Code'))).not.toContain('It works.');
});

it('keeps what is typed while the card is saved', async () => {
  let answer = () => {};
  await open({ 'PUT /api/env': () => new Promise<void>((done) => { answer = done; }) });
  await fill(field('Claude Code', 'Anthropic API key'), 'sk-new');
  await press('Save Claude Code');
  await fill(field('Claude Code', 'Model'), 'claude-sonnet-5');
  answer();
  await settle();
  expect(field('Claude Code', 'Anthropic API key').value).toBe('');
  expect(field('Claude Code', 'Model').value).toBe('claude-sonnet-5');
});

it('saves the default harness and the place of the keys at once, and keeps the stored one when that fails', async () => {
  const { saved } = await open({ 'PUT /api/env': (body: { secret_store?: string }) => (body.secret_store ? new Refusal(500, 'Unlock the keyring.') : null) });
  await press('Default harness');
  await press('Cursor');
  await press('Where keys are kept');
  await press('Keyring of this computer');
  expect(saved()).toEqual([{ default_sandbox: 'cursor' }, { secret_store: 'keyring' }]);
  expect(alerts()).toEqual(['The choice was not saved. Unlock the keyring.']);
  expect(text(card('All harnesses'))).toContain('Settings file');
});

it('asks before the page is left with something unsaved', async () => {
  const { router } = await open();
  await fill(field('Claude Code', 'Model'), 'claude-sonnet-5');
  const leaving = router.push('/board');
  await settle();
  const dialog = useDialogStore();
  expect(dialog.active?.title).toBe('Leave without saving?');
  dialog.dismiss();
  await leaving;
  expect(router.currentRoute.value.path).toBe('/settings');
  await press('Discard the changes to Claude Code');
  await router.push('/board');
  expect(router.currentRoute.value.path).toBe('/board');
});

it('waits for a sign-in that is made on another page, and shows the token it brought', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
  const later = (ms: number) => vi.advanceTimersByTimeAsync(ms);
  const opened = vi.fn();
  vi.stubGlobal('open', opened);
  let state = 'pending';
  const env: Record<string, unknown> = { ...ENV };
  serve({
    'GET /api/env': () => ({ ...env }), 'GET /api/config': { sandboxes: SANDBOXES },
    'POST /api/auth/claude/start': { authorize_url: 'https://claude.example/authorize' },
    'GET /api/auth/claude/status': () => ({ state }),
  });
  const shown = show(HarnessTab, { pinia: stores() });
  await later(50);
  await shown;
  control('Sign in with Claude').click();
  await later(2100);
  expect(opened).toHaveBeenCalledWith('https://claude.example/authorize', '_blank', 'noopener');
  expect(control('Open it again').getAttribute('href')).toBe('https://claude.example/authorize');
  state = 'success';
  env.oauth_token = 'sk-o...9876';
  await later(2100);
  await later(50);
  expect(control('Sign in with Claude')).toBeTruthy();
  expect(field('Claude Code', 'Sign-in token').placeholder).toBe('Saved: sk-o...9876');
});

it('opens no page for a sign-in once Settings was left', async () => {
  const opened = vi.fn();
  vi.stubGlobal('open', opened);
  let answer = (_: unknown) => {};
  serve({ 'GET /api/env': ENV, 'GET /api/config': { sandboxes: SANDBOXES }, 'POST /api/auth/claude/start': () => new Promise((done) => { answer = done; }) });
  const shown = ref(true);
  await show({ render: () => (shown.value ? h(HarnessTab) : null) }, { pinia: stores() });
  await press('Sign in with Claude');
  shown.value = false;
  await settle();
  answer({ authorize_url: 'https://claude.example/authorize' });
  await settle();
  expect(opened).not.toHaveBeenCalled();
});

it('says why a sign-in did not work', async () => {
  await open({ 'POST /api/auth/codex/start': new Refusal(500, 'The port is in use.') });
  await press('Sign in with OpenAI');
  expect(alerts()).toEqual(['You are not signed in. The port is in use.']);
});

it('offers no sign-in while another address is used', async () => {
  await open({}, { base_url: 'https://models.example.com' });
  expect(() => control('Sign in with Claude')).toThrow();
});
