import { afterEach, expect, it, vi } from 'vitest';
import { h, ref } from 'vue';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import { MODELS, settingsWith } from '../../tests/models';
import { alerts, control, field as fieldNamed, fill, key, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import ModelsTab from './ModelsTab.vue';

const ENV = {
  secret_store: 'file', oauth_token: '', api_key: 'sk-a...1234', base_url: '', openai_api_key: '', openai_base_url: '', cursor_api_key: '',
  model: '', test_model: '', small_model: '',
};

async function open(answers: Record<string, unknown> = {}, over: Record<string, unknown> = {}, config = settingsWith()) {
  const env: Record<string, unknown> = { ...ENV, ...over };
  const server = serve({
    'GET /api/env': () => ({ ...env }),
    'PUT /api/env': (body: Record<string, unknown>) => { Object.assign(env, body); },
    'GET /api/config': config,
    ...answers,
  });
  const pinia = stores();
  useConfigStore().server = config;
  const page = await show(ModelsTab, { pinia, at: '/settings?tab=models' });
  return { ...page, server, env, saved: () => server.sent('PUT /api/env') };
}
const card = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
function field(harness: string, label: string) {
  const row = [...card(harness).querySelectorAll('label')].find((l) => l.textContent!.trim().startsWith(label))!;
  return row.querySelector('input')!;
}
const text = (el: Element) => el.textContent!.replace(/\s+/g, ' ').trim();

afterEach(() => vi.useRealTimers());

it('has a card for every account and says what one lacks', async () => {
  const missing = settingsWith({ models: MODELS!.map((m) => (m.account === 'others'
    ? { ...m, ready: false, missing: 'OpenCode is not on this computer.', install: { name: 'OpenCode', page: 'https://opencode.ai/docs/' } }
    : m.account === 'openai' ? { ...m, install: { name: 'Codex', command: 'npm install -g @openai/codex' } } : m)) });
  await open({ 'GET /api/config': missing }, {}, missing);
  for (const name of ['Claude', 'OpenAI', 'Cursor', 'Other providers']) expect(card(name)).toBeTruthy();
  expect(text(card('OpenAI'))).toContain('Not ready');
  expect(text(card('OpenAI'))).toContain('OpenAI is not connected.');
  expect(text(card('OpenAI'))).toContain('npm install -g @openai/codex');
  expect(control('How OpenCode is installed').getAttribute('href')).toBe('https://opencode.ai/docs/');
  expect(text(card('Claude'))).not.toContain('Not ready');
});

it('says whose agents can read files while they write up a note', async () => {
  await open();
  const reading = ['Claude', 'OpenAI', 'Cursor', 'Other providers'].filter((name) => text(card(name)).includes('can read files on this computer'));
  expect(reading).toEqual(['OpenAI', 'Cursor', 'Other providers']);
});

it('has a model for each kind of work, which is saved at once', async () => {
  const { saved } = await open({}, { test_model: 'gpt-5' });
  expect(control('Model for work').textContent).toContain('The first account that is ready');
  expect(control('Model for tests').textContent).toContain('GPT-5');
  await press('Model for work');
  await press(/^Opus 4.6/);
  await press('Model for tests');
  await press('The model of the task');
  await press('Model for small things');
  await fill(fieldNamed('Find a model, or enter its name'), 'claude/a-model-of-mine');
  await key(fieldNamed('Find a model, or enter its name'), 'Enter');
  expect(saved()).toEqual([{ model: 'claude-opus-4-6' }, { test_model: '' }, { small_model: 'claude/a-model-of-mine' }]);
  expect(control('Model for work').textContent).toContain('Opus 4.6');
  expect(control('Model for small things').textContent).toContain('a-model-of-mine');
});

it('sends only what was changed', async () => {
  const { saved } = await open();
  await fill(field('Claude', 'Address of the API'), 'https://models.example.com');
  await fill(field('Claude', 'Anthropic API key'), ' sk-new ');
  await press('Save Claude');
  expect(saved()).toEqual([{ api_key: 'sk-new', base_url: 'https://models.example.com' }]);
  expect(() => control('Save Claude')).toThrow();
  // The key is not kept on the page.
  expect(field('Claude', 'Anthropic API key').value).toBe('');
});

it('takes an address away with an empty field, and leaves a stored key alone', async () => {
  const { saved } = await open({}, { base_url: 'https://models.example.com' });
  await fill(field('Claude', 'Anthropic API key'), 'x');
  await fill(field('Claude', 'Anthropic API key'), '');
  await fill(field('Claude', 'Address of the API'), '');
  await press('Save Claude');
  expect(saved()).toEqual([{ base_url: '' }]);
});

it('keeps what is typed in one card while another is saved', async () => {
  const { saved } = await open();
  await fill(field('Cursor', 'Cursor API key'), 'key-1');
  await fill(field('Claude', 'Sign-in token'), 'token-1');
  await press('Save Claude');
  expect(saved()).toEqual([{ oauth_token: 'token-1' }]);
  expect(field('Cursor', 'Cursor API key').value).toBe('key-1');
});

it.each([
  ['Anthropic API key', 'not a key', 'A key has no spaces.'],
  ['Address of the API', 'http://example.com', 'Enter an address that starts with https://.'],
])('refuses %s "%s" beside the field', async (label, typed, says) => {
  await open();
  await fill(field('Claude', label), typed);
  expect(alerts()).toEqual([says]);
  expect((control('Save Claude') as HTMLButtonElement).disabled).toBe(true);
  await press('Discard the changes to Claude');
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
    'POST /api/env/test': (body: { account: string }) => (body.account === 'claude'
      ? { works: true, answer: 'PASS' }
      : { works: false, answer: 'The command cursor-agent was not found.' }),
  });
  await fill(field('Claude', 'Anthropic API key'), 'sk-new');
  await press('Test Claude');
  await press('Test Cursor');
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude', api_key: 'sk-new' }, { account: 'cursor' }]);
  expect(text(card('Claude'))).toContain('It works.');
  expect(alerts()).toEqual(['The test failed. The command cursor-agent was not found.']);
  expect(saved()).toEqual([]);
});

it('takes the result of a test away once something else is typed or discarded', async () => {
  await open({ 'POST /api/env/test': { works: true, answer: 'PASS' } });
  await press('Test Claude');
  expect(text(card('Claude'))).toContain('It works.');
  await fill(field('Claude', 'Anthropic API key'), 'sk-other');
  expect(text(card('Claude'))).not.toContain('It works.');
  await press('Test Claude');
  expect(text(card('Claude'))).toContain('It works.');
  await press('Discard the changes to Claude');
  expect(text(card('Claude'))).not.toContain('It works.');
});

it('keeps what is typed while the card is saved', async () => {
  let answer = () => {};
  await open({ 'PUT /api/env': () => new Promise<void>((done) => { answer = done; }) });
  await fill(field('Claude', 'Anthropic API key'), 'sk-new');
  await press('Save Claude');
  await fill(field('Claude', 'Sign-in token'), 'token-1');
  answer();
  await settle();
  expect(field('Claude', 'Anthropic API key').value).toBe('');
  expect(field('Claude', 'Sign-in token').value).toBe('token-1');
});

it('saves the place of the keys at once, and keeps the stored one when that fails', async () => {
  const { saved } = await open({ 'PUT /api/env': (body: { secret_store?: string }) => (body.secret_store ? new Refusal(500, 'Unlock the keyring.') : null) });
  await press('Where keys are kept');
  await press('Keyring of this computer');
  expect(saved()).toEqual([{ secret_store: 'keyring' }]);
  expect(alerts()).toEqual(['The choice was not saved. Unlock the keyring.']);
  expect(text(card('Keys'))).toContain('Settings file');
});

it('asks before the page is left with something unsaved', async () => {
  const { router } = await open();
  await fill(field('Claude', 'Sign-in token'), 'token-1');
  const leaving = router.push('/board');
  await settle();
  const dialog = useDialogStore();
  expect(dialog.active?.title).toBe('Leave without saving?');
  dialog.dismiss();
  await leaving;
  expect(router.currentRoute.value.path).toBe('/settings');
  await press('Discard the changes to Claude');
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
    'GET /api/env': () => ({ ...env }), 'GET /api/config': settingsWith(),
    'POST /api/auth/claude/start': { authorize_url: 'https://claude.example/authorize' },
    'GET /api/auth/claude/status': () => ({ state }),
  });
  const shown = show(ModelsTab, { pinia: stores() });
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
  expect(field('Claude', 'Sign-in token').placeholder).toBe('Saved: sk-o...9876');
});

it('opens no page for a sign-in once Settings was left', async () => {
  const opened = vi.fn();
  vi.stubGlobal('open', opened);
  let answer = (_: unknown) => {};
  serve({ 'GET /api/env': ENV, 'GET /api/config': settingsWith(), 'POST /api/auth/claude/start': () => new Promise((done) => { answer = done; }) });
  const shown = ref(true);
  await show({ render: () => (shown.value ? h(ModelsTab) : null) }, { pinia: stores() });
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
