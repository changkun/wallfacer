import { afterEach, expect, it, vi } from 'vitest';
import type { AccountSignIn, AccountTestResponse, EnvConfig, ModelAccount } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import { allReady, MODELS, settingsWith } from '../../tests/models';
import { alerts, control, field as fieldNamed, fill, key, later, press, Refusal, serve, settle, show, stores, type Answers } from '../../tests/page';
import ModelsTab from './ModelsTab.vue';

const ENV = {
  secret_store: 'file', oauth_token: '', api_key: 'sk-a...1234', base_url: '', openai_api_key: '', openai_base_url: '', cursor_api_key: '',
  model: '', test_model: '', small_model: '',
};

const SIGNED_IN: AccountSignIn = { state: 'none', by: 'sign_in', signed_in: true, command: 'claude auth login' };

async function open<Call extends string>(answers?: Answers<Call>, over: Partial<EnvConfig> = {}, config = settingsWith()) {
  const env: Partial<EnvConfig> = { ...ENV, ...over };
  const server = serve({
    'GET /api/env': () => ({ ...env }),
    'PUT /api/env': (body: Partial<EnvConfig>) => { Object.assign(env, body); },
    'GET /api/config': config,
    'GET /api/auth/claude/status': SIGNED_IN, 'GET /api/auth/openai/status': SIGNED_IN,
  }, answers);
  const pinia = stores();
  useConfigStore().server = config;
  const page = await show(ModelsTab, { pinia, at: '/settings?tab=models' });
  return { ...page, server, env, saved: () => server.sent('PUT /api/env') };
}
const card = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
function field(harness: string, label: string) {
  return [...card(harness).querySelectorAll('label')].find((l) => l.textContent!.trim().startsWith(label))!.control as HTMLInputElement;
}
/** The one word about an account, beside its name. */
const state = (name: string) => text(card(name).querySelector('header [role="status"]')!);
/** The settings of a server that remembers these tests of accounts. */
const remembers = (checked: Partial<Record<ModelAccount, Partial<AccountTestResponse>>>, models = MODELS!) => settingsWith({
  models: models.map((m) => (checked[m.account] ? { ...m, checked: { works: true, at: new Date(Date.now() - 4 * 60_000).toISOString(), ...checked[m.account] } } : m)),
});
const text = (el: Element) => el.textContent!.replace(/\s+/g, ' ').trim();

afterEach(() => vi.useRealTimers());

it('has a card for every account and says what is not installed', async () => {
  const missing = settingsWith({ models: MODELS!.map((m) => (m.account === 'others'
    ? { ...m, ready: false, missing: 'OpenCode is not installed.', install: { name: 'OpenCode', page: 'https://opencode.ai/docs/' } }
    : m.account === 'openai' ? { ...m, install: { name: 'Codex', command: 'npm install -g @openai/codex' } }
      : m.account === 'cursor' ? { ...m, ready: false, missing: 'Cursor CLI is not at /nowhere/agent.', install: { name: 'Cursor CLI' } } : m)) });
  let config = missing;
  await open({ 'GET /api/config': () => config }, {}, missing);
  for (const name of ['OpenAI', 'Cursor', 'Other providers']) expect(state(name)).toBe('Not installed');
  expect(state('Claude')).not.toBe('Not installed');
  expect(text(card('OpenAI'))).toContain('Codex is not installed');
  expect(text(card('OpenAI'))).toContain('npm install -g @openai/codex');
  expect(control('Install OpenCode').getAttribute('href')).toBe('https://opencode.ai/docs/');
  expect(text(card('Cursor'))).toContain('Cursor CLI is not at /nowhere/agent.');
  expect(() => control(/^(Test|Sign in)/, card('OpenAI'))).toThrow();
  // A key does not take the place of the program.
  expect(text(card('OpenAI'))).not.toContain('instead');
  expect(control('API key and base URL', card('OpenAI'))).toBeTruthy();
  config = settingsWith();
  await press('Check again for Codex');
  expect(state('OpenAI')).toBe('Connected');
});

it('says whose agents can read files while they write up a note', async () => {
  await open();
  const reading = ['Claude', 'OpenAI', 'Cursor', 'Other providers'].filter((name) => text(card(name)).includes('can always read files on this computer'));
  expect(reading).toEqual(['OpenAI', 'Cursor', 'Other providers']);
});

it('has a model for each kind of work, which is saved at once', async () => {
  const { saved } = await open({}, { test_model: 'gpt-5' });
  expect(control(/^Default model/).title).toContain('First connected account');
  expect(control(/^Model for tests/).title).toContain('GPT-5');
  await press(/^Default model/);
  await press('Older versions');
  await press('Opus 4.6');
  await press(/^Model for tests/);
  await press('Same as the task');
  await press(/^Model for titles/);
  await press('Older versions');
  await fill(fieldNamed('Search or enter a model'), 'claude/a-model-of-mine');
  await key(fieldNamed('Search or enter a model'), 'Enter');
  expect(saved()).toEqual([{ model: 'claude-opus-4-6' }, { test_model: '' }, { small_model: 'claude/a-model-of-mine' }]);
  expect(control(/^Default model/).title).toContain('Opus 4.6');
  expect(control(/^Model for titles/).title).toContain('a-model-of-mine');
});

it.each([
  ['claude/sonnet', 'Default (Sonnet)'],
  [undefined, 'Default model'],
])('says what does small things when none is chosen: %s', async (small_model, says) => {
  await open({}, {}, settingsWith({ small_model }));
  expect(control(/^Model for titles/).textContent).toContain(says);
});

it('sends only what was changed', async () => {
  const { saved } = await open();
  await fill(field('Claude', 'API base URL'), 'https://models.example.com');
  await fill(field('Claude', 'API key'), ' sk-new ');
  await press('Save Claude');
  expect(saved()).toEqual([{ api_key: 'sk-new', base_url: 'https://models.example.com' }]);
  expect(() => control('Save Claude')).toThrow();
  // The key is not kept on the page.
  expect(field('Claude', 'API key').value).toBe('');
});

it('takes an address away with an empty field, and leaves a stored key alone', async () => {
  const { saved } = await open({}, { base_url: 'https://models.example.com' });
  await fill(field('Claude', 'API key'), 'x');
  await fill(field('Claude', 'API key'), '');
  await fill(field('Claude', 'API base URL'), '');
  await press('Save Claude');
  expect(saved()).toEqual([{ base_url: '' }]);
});

it('keeps what is typed in one card while another is saved', async () => {
  const { saved } = await open();
  await press(/API key/, card('Cursor'));
  await fill(field('Cursor', 'API key'), 'key-1');
  await fill(field('Claude', 'Token from claude setup-token'), 'token-1');
  await press('Save Claude');
  expect(saved()).toEqual([{ oauth_token: 'token-1' }]);
  expect(field('Cursor', 'API key').value).toBe('key-1');
});

it.each([
  ['API key', 'not a key', 'The key cannot contain spaces.'],
  ['API base URL', 'http://example.com', 'Enter a URL that starts with https://.'],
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
  await press(/API key/, card('Cursor'));
  await fill(field('Cursor', 'API key'), 'key-1');
  await press('Save Cursor');
  expect(alerts()).toEqual(['The changes were not saved. The keyring is locked.']);
  expect(field('Cursor', 'API key').value).toBe('key-1');
});

it('tests what is typed before it is saved, and says so beside it', async () => {
  const { server, saved } = await open({
    'POST /api/env/test': (body: { account: string }) => (body.account === 'claude'
      ? { works: true, answer: 'PASS' }
      : { works: false, answer: 'The key was refused.' }),
  });
  await fill(field('Claude', 'API key'), 'sk-new');
  await press('Test Claude');
  await press(/API key/, card('Cursor'));
  await fill(field('Cursor', 'API key'), 'key-1');
  await press('Test Cursor');
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude', api_key: 'sk-new' }, { account: 'cursor', cursor_api_key: 'key-1' }]);
  expect(text(card('Claude').querySelector('footer')!)).toContain('Test passed');
  expect(alerts()).toEqual(['The test failed. The key was refused.']);
  expect(saved()).toEqual([]);
  // The agents still use what is saved.
  expect(state('Claude')).toBe('Connected');
  expect(state('Cursor')).toBe('Not tested');
});

it('takes the result of a test away once something else is typed', async () => {
  await open({ 'POST /api/env/test': { works: true, answer: 'PASS' } });
  await fill(field('Claude', 'API key'), 'sk-new');
  await press('Test Claude');
  expect(text(card('Claude'))).toContain('Test passed');
  await fill(field('Claude', 'API key'), 'sk-other');
  expect(text(card('Claude'))).not.toContain('Test passed');
  await press('Discard the changes to Claude');
  expect(card('Claude').querySelector('footer')).toBeNull();
});

it('keeps what is typed while the card is saved', async () => {
  let answer = () => {};
  const { server } = await open({ 'PUT /api/env': () => new Promise<void>((done) => { answer = done; }), 'POST /api/env/test': { works: true } });
  await fill(field('Claude', 'API key'), 'sk-new');
  await press('Save Claude');
  await fill(field('Claude', 'Token from claude setup-token'), 'token-1');
  answer();
  await settle();
  expect(field('Claude', 'API key').value).toBe('');
  expect(field('Claude', 'Token from claude setup-token').value).toBe('token-1');
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude' }]); // only what is saved is tested by itself
});

it('saves the place of the keys at once, and keeps the stored one when that fails', async () => {
  const { saved } = await open({ 'PUT /api/env': (body: { secret_store?: string }) => (body.secret_store ? new Refusal(500, 'Unlock the keyring.') : null) });
  await press('Key storage');
  await press('System keyring');
  expect(saved()).toEqual([{ secret_store: 'keyring' }]);
  expect(alerts()).toEqual(['The setting was not saved. Unlock the keyring.']);
  expect(text(card('Key storage'))).toContain('Settings file');
});

it('asks before the page is left with something unsaved', async () => {
  const { router } = await open();
  await fill(field('Claude', 'Token from claude setup-token'), 'token-1');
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

it.each<[Partial<AccountSignIn>, string, string, string, string?]>([
  [{ by: 'sign_in', signed_in: true, email: 'mara@example.com', plan: 'max' }, 'Connected', 'Signed in as mara@example.com · Max', 'Sign in again'],
  [{ by: 'sign_in', signed_in: true, plan: 'a new one' }, 'Connected', 'Signed in', 'Sign in again'],
  [{ by: 'none' }, 'Not connected', 'Not signed in', 'Sign in with Claude'],
  [{ by: 'token' }, 'Not tested', 'Uses the saved token', 'Sign in with Claude', 'Signing in replaces it'],
  [{ by: 'key', signed_in: true }, 'Not tested', 'Uses the saved API key', 'Sign in again', 'Remove it to use your sign-in'],
  [{ by: 'shell' }, 'Not tested', 'Uses an API key from your environment', 'Sign in with Claude'],
  [{ by: 'command' }, 'Not tested', 'Uses the key from your Claude Code settings', 'Sign in with Claude', 'Takes precedence over a sign-in'],
])('says in one word whether an account can be used, and with what, %o', async (is, word, uses, offers, and) => {
  await open({ 'GET /api/auth/claude/status': { state: 'none', command: 'claude auth login', ...is } });
  expect(state('Claude')).toBe(word);
  expect(text(card('Claude').querySelector('.row-title')!)).toBe(uses);
  expect(card('Claude').querySelector('.row-help')?.textContent?.trim(), 'a second line only for what a sign-in changes').toBe(and);
  expect(control(offers, card('Claude'))).toBeTruthy();
  expect(card('Claude').textContent!.includes('Test')).toBe(is.by !== 'none');
});

it('says what the last test has found, of every account', async () => {
  const server = remembers({ claude: {}, openai: { works: false, answer: 'The key was refused.' }, cursor: {}, others: { works: false } }, allReady().models);
  await open({}, { openai_api_key: 'sk-o...1234' }, server);
  expect(['Claude', 'OpenAI', 'Cursor', 'Other providers'].map(state)).toEqual(['Connected', 'Not working', 'Connected', 'Not working']);
  for (const name of ['Claude', 'OpenAI', 'Cursor', 'Other providers']) expect(text(card(name))).toContain('Tested 4m ago');
  expect(alerts()).toEqual(['The key was refused.', 'The agent did not respond.']);
});

it.each<[string, Partial<EnvConfig>, string]>([
  // Somebody has signed out in a terminal since.
  ['at the provider', {}, 'Not connected'],
  // Such a server can do without a key.
  ['at another address', { base_url: 'https://models.example.com' }, 'Connected'],
])('knows what a test is worth when nobody is signed in, %s', async (_, env, word) => {
  await open({ 'GET /api/auth/claude/status': { state: 'none', by: 'none', command: 'claude auth login' } }, { api_key: '', ...env }, remembers({ claude: {} }));
  expect(state('Claude')).toBe(word);
});

it('does not count a key of the terminal that agents cannot use', async () => {
  await open({ 'GET /api/auth/openai/status': { state: 'none', by: 'shell', command: 'codex login' } });
  expect(state('OpenAI')).toBe('Not connected');
  expect(text(card('OpenAI'))).toContain('Not signed in');
});

it('says that it is testing, and then what came of it', async () => {
  let config = settingsWith();
  const test = later<AccountTestResponse>();
  const { server } = await open({ 'GET /api/config': () => config, 'POST /api/env/test': () => test.answer });
  await press('Test Claude');
  expect(state('Claude')).toBe('Testing…');
  expect((control('Sign in again', card('Claude')) as HTMLButtonElement).disabled).toBe(true);
  config = remembers({ claude: { works: false, answer: 'Invalid API key' } });
  test.give({ works: false, answer: 'Invalid API key', at: '' });
  await settle();
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude' }]);
  expect(state('Claude')).toBe('Not working');
  expect(alerts()).toEqual(['Invalid API key']);
});

it('says that a test did not run', async () => {
  await open({ 'POST /api/env/test': new Refusal(500, 'The disk is full.') });
  await press('Test Other providers');
  expect(alerts()).toEqual(['The test did not run. The disk is full.']);
  expect(state('Other providers')).toBe('Not tested');
});

it('tests an account once its key is saved', async () => {
  let config = settingsWith();
  const { server, saved } = await open({
    'GET /api/config': () => config,
    'POST /api/env/test': () => { config = remembers({ cursor: {} }); return { works: true }; },
  });
  await press(/API key/, card('Cursor'));
  await fill(field('Cursor', 'API key'), 'key-1');
  await press('Save Cursor');
  expect(saved()).toEqual([{ cursor_api_key: 'key-1' }]);
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'cursor' }]); // what is saved
  expect(state('Cursor')).toBe('Connected');
});

it('tests nothing while there is no way in', async () => {
  const { server } = await open({ 'GET /api/auth/claude/status': { state: 'none', by: 'none', command: 'claude auth login' } }, { api_key: '' });
  await press('Use an API key instead', card('Claude'));
  await fill(field('Claude', 'API base URL'), 'https://models.example.com');
  await press('Save Claude');
  expect(state('Claude')).toBe('Not connected');
  expect(server.sent('POST /api/env/test')).toEqual([]);
});

it('keeps the fields folded until they are needed', async () => {
  await open({}, { api_key: '', openai_base_url: 'https://models.example.com' });
  expect(card('Claude').querySelector('input')).toBeNull();
  expect(field('OpenAI', 'API base URL').value).toBe('https://models.example.com');
  await press('Use an API key instead', card('Claude'));
  expect([...card('Claude').querySelectorAll('.row-stacks')].slice(1).map(text)).toEqual(['API key', 'Token from claude setup-token', 'API base URL']);
  expect([...card('Claude').querySelectorAll('input')].map((i) => i.placeholder)).toEqual(['Not set', 'Not set', 'https://api.anthropic.com']);
});

it('tests a sign-in by itself once the program has it', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] });
  const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);
  let is: AccountSignIn = { state: 'none', by: 'sign_in', signed_in: true, command: 'claude auth login' };
  let config = remembers({ claude: { works: false, answer: 'The sign-in has expired.' } });
  const test = later<AccountTestResponse>();
  const server = serve({
    'GET /api/env': { ...ENV, api_key: '' }, 'GET /api/config': () => config,
    'GET /api/auth/openai/status': SIGNED_IN, 'GET /api/auth/claude/status': () => is,
    'POST /api/auth/claude/start': () => { is = { state: 'waiting', command: 'claude auth login' }; },
    'POST /api/env/test': () => test.answer,
  });
  const pinia = stores();
  useConfigStore().server = config;
  const shown = show(ModelsTab, { pinia });
  await wait(50);
  await shown;
  expect(state('Claude')).toBe('Not working');
  control('Sign in again', card('Claude')).click();
  await wait(50);
  expect(server.sent('POST /api/auth/claude/start')).toHaveLength(1);
  expect(state('Claude')).toBe('Signing in…');
  expect(text(card('Claude'))).toContain('Continue in your browser');
  // The person agrees there.
  is = { state: 'none', by: 'sign_in', signed_in: true, email: 'mara@example.com', command: 'claude auth login' };
  config = settingsWith();
  await wait(4100);
  expect(state('Claude')).toBe('Testing…');
  config = remembers({ claude: {} });
  test.give({ works: true, at: '' });
  await wait(5000);
  expect(state('Claude')).toBe('Connected');
  expect(text(card('Claude'))).toContain('Signed in as mara@example.com');
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude' }]);
});

it('tests an account to which somebody signs in with a terminal', async () => {
  let is: AccountSignIn = { state: 'none', by: 'none', command: 'claude auth login' };
  const { server } = await open({ 'GET /api/auth/claude/status': () => is, 'POST /api/env/test': { works: true } }, { api_key: '' });
  is = SIGNED_IN;
  document.dispatchEvent(new Event('visibilitychange')); // they come back to the page
  await settle();
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude' }]);
  expect(state('Claude')).toBe('Connected');
});

it('ends a sign-in that the person does not go on with', async () => {
  let is: AccountSignIn = { state: 'waiting', command: 'codex login' };
  const { server } = await open({
    'GET /api/auth/openai/status': () => is,
    'POST /api/auth/openai/cancel': () => { is = SIGNED_IN; }, // that of before
  });
  await press('Cancel sign-in');
  expect(server.sent('POST /api/auth/openai/cancel')).toHaveLength(1);
  expect(text(card('OpenAI'))).toContain('Signed in');
  expect(server.sent('POST /api/env/test')).toEqual([]);
});

it('says why a sign-in did not work', async () => {
  await open({
    'GET /api/auth/claude/status': { state: 'failed', why: 'The sign-in timed out after 10 minutes.', by: 'none', command: 'claude auth login' },
    'POST /api/auth/openai/start': new Refusal(409, 'The program that signs in is not installed.'),
  });
  expect(alerts()).toEqual(['The sign-in timed out after 10 minutes. Try again.']);
  await press('Sign in again', card('OpenAI'));
  expect(alerts()).toContain('The sign-in did not start. The program that signs in is not installed.');
});

it('offers no sign-in while another address is used', async () => {
  await open({ 'GET /api/auth/claude/status': { state: 'none', by: 'none', command: 'claude auth login' } }, { base_url: 'https://models.example.com' });
  expect(text(card('Claude'))).toContain('No API key for this base URL');
  expect(() => control(/^Sign in/, card('Claude'))).toThrow();
});

it('takes a saved key away after a question, and asks again with what the agents get in', async () => {
  let is: AccountSignIn = { state: 'none', by: 'key', signed_in: true, command: 'claude auth login' };
  const { saved } = await open({ 'GET /api/auth/claude/status': () => is });
  expect(() => control('Remove the token')).toThrow(); // none is saved
  await press('Remove the API key');
  const dialog = useDialogStore();
  expect(dialog.active?.title).toBe('Remove the API key of Claude?');
  dialog.dismiss();
  await settle();
  expect(saved()).toEqual([]);
  await press('Remove the API key');
  is = SIGNED_IN;
  dialog.accept();
  await settle();
  expect(saved()).toEqual([{ remove: ['api_key'] }]);
  expect(text(card('Claude'))).toContain('Signed in');
});
