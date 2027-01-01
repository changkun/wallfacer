import { afterEach, expect, it, vi } from 'vitest';
import type { AccountSignIn, AccountTestResponse, DeviceStatus, EnvConfig, HostedAgent, LatereConnection, ModelAccount } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import { allReady, MODELS, settingsWith } from '../../tests/models';
import { alerts, control, field as fieldNamed, fill, key, later, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../tests/page';
import ModelsTab from './ModelsTab.vue';

const ENV = {
  secret_store: 'file', oauth_token: '', api_key: 'sk-a...1234', base_url: '', openai_api_key: '', openai_base_url: '', xai_api_key: '', latere_api_key: '', latere_base_url: '',
  model: '', review_model: '', small_model: '',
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
/** Opens the rows of accounts, or closes them. */
const unfold = async (...names: string[]) => { for (const name of names) await press(name, card(name)); };
/** The one word about an account, at the end of its row, or nothing for one that is not used. */
const state = (name: string) => text(card(name).querySelector('[role="status"]')!);
const row = (name: string) => textsIn(card(name).querySelector('.row')!);
/** The settings of a server that remembers these tests of accounts. */
const remembers = (checked: Partial<Record<ModelAccount, Partial<AccountTestResponse>>>, models = MODELS!) => settingsWith({
  models: models.map((m) => (checked[m.account] ? { ...m, checked: { works: true, at: new Date(Date.now() - 4 * 60_000).toISOString(), ...checked[m.account] } } : m)),
});
const text = (el: Element) => el.textContent!.replace(/\s+/g, ' ').trim();

afterEach(() => vi.useRealTimers());

it('has a row for every account, and behind it what is not installed', async () => {
  const missing = settingsWith({ models: MODELS!.map((m) => (m.account === 'others'
    ? { ...m, ready: false, missing: 'OpenCode is not installed.', install: { name: 'OpenCode', page: 'https://opencode.ai/docs/' } }
    : m.account === 'openai' ? { ...m, install: { name: 'Codex', command: 'npm install -g @openai/codex' } }
      : m.account === 'grok' ? { ...m, ready: false, missing: 'Grok Build is not at /nowhere/grok.', install: { name: 'Grok Build' } } : m)) });
  let config = missing;
  await open({ 'GET /api/config': () => config }, {}, missing);
  expect(['Latere', 'Claude', 'OpenAI', 'Grok Build', 'Other providers'].map(state)).toEqual(['', 'Connected', '', '', '']);
  await unfold('OpenAI', 'Grok Build', 'Other providers');
  expect(text(card('OpenAI'))).toContain('Install Codex');
  expect(text(card('OpenAI'))).toContain('npm install -g @openai/codex');
  expect(control('Install OpenCode').getAttribute('href')).toBe('https://opencode.ai/docs/');
  expect(text(card('Grok Build'))).toContain('Grok Build is not at /nowhere/grok.');
  expect(() => control(/^(Test|Sign in)/, card('OpenAI'))).toThrow();
  // A key does not take the place of the program.
  expect(text(card('OpenAI'))).not.toContain('instead');
  expect(field('OpenAI', 'Key')).toBeTruthy();
  config = settingsWith();
  await press('Check for Codex');
  expect(state('OpenAI')).toBe('Connected');
});

it('has only a key for an account that nobody signs in to from here, and leads to where one is made', async () => {
  let config = settingsWith();
  const { saved, server } = await open({
    'GET /api/config': () => config,
    'POST /api/env/test': () => { config = remembers({ latere: {} }); return { works: true }; },
  });
  expect(document.querySelector('section[aria-label="Accounts"] section')!.getAttribute('aria-label')).toBe('Latere');
  await unfold('Latere');
  expect(text(card('Latere'))).not.toContain('Connection');
  expect(control('Create key').getAttribute('href')).toBe('https://platform.latere.ai/console/keys');
  await fill(field('Latere', 'Key'), 'lat-1');
  await press('Save Latere');
  await settle();
  expect(saved()).toEqual([{ latere_api_key: 'lat-1' }]);
  expect(server.sent('POST /api/env/test'), 'it is tested at once').toEqual([{ account: 'latere' }]);
  expect(state('Latere')).toBe('Connected');
  expect(row('Latere')).toContain('Saved key');
  expect(() => control('Create key')).toThrow();
});

it('has an agent for whoever signs in at latere.ai, and says what is still missing for it and what it sees', async () => {
  const latere = (over: object) => settingsWith({ auth_enabled: true, models: MODELS!.map((m) => (m.account === 'latere' ? { ...m, ...over } : m)) });
  let config = latere({});
  let polled: DeviceStatus = 'pending';
  vi.useFakeTimers({ shouldAdvanceTime: true });
  await open({
    'GET /api/config': () => config, 'GET /api/me': { sub: 'ada', email: 'ada@example.com', name: 'Ada' },
    'POST /api/auth/device/start': { user_code: 'ABCD-1234', verification_uri: 'https://auth.latere.ai/device', verification_uri_complete: 'https://auth.latere.ai/device?user_code=ABCD-1234' },
    'GET /api/auth/device/poll': () => ({ status: polled }),
  }, {}, config);
  await unfold('Latere');
  expect(state('Latere')).toBe('');
  expect(text(card('Latere'))).toContain('What it reads is sent to latere.ai and saved there.');
  await press('Sign in with Latere');
  await settle();
  expect(text(document.querySelector('[role="dialog"]')!)).toContain('ABCD-1234');

  config = latere({ agent: { ready: false, missing: 'This computer is not connected to latere.ai.', command: 'latere devices connect --folder ~/.latere/worktrees' } });
  polled = 'done';
  await vi.advanceTimersByTimeAsync(4000);
  expect(document.querySelector('[role="dialog"]'), 'it closes by itself').toBeNull();
  expect(text(card('Latere'))).toMatch(/This computer is not connected to latere\.ai\.\s*latere devices connect --folder ~\/\.latere\/worktrees/);
  expect(state('Latere')).toBe('');
  expect(() => control('Sign in with Latere')).toThrow();
  expect(() => control('Test Latere')).toThrow();

  config = latere({ ready: true, missing: undefined, agent: { ready: true } });
  await press('Check the agent');
  expect(state('Latere')).toBe('Connected');
  expect(control('Test Latere')).toBeTruthy();
  expect(() => control('Check the agent')).toThrow();
  expect(text(card('Latere'))).toContain('What it reads is sent to latere.ai and saved there.');
});

const TERMS = { consent: 'sha256:1', facts: [
  { text: 'Sessions you start in Latere will run commands and read and edit files on this computer, in these folders only:', items: ['~/.latere/worktrees (read-write)'] },
  { text: 'Network: commands may reach these hosts only:', items: ['github.com'], note: 'A host that accepts writes, such as a git host, can carry data out.' },
] };
/** The row of an account at latere.ai whose agent is so, on a server that connects the computer. */
async function agentAt(agent: HostedAgent, connect: (body: { on: boolean; consent: string }) => LatereConnection | Refusal = () => ({})) {
  const withAgent = (is: HostedAgent) => settingsWith({ auth_enabled: true, models: MODELS!.map((m) => (m.account === 'latere' ? { ...m, ready: is.ready, agent: is } : m)) });
  let config = withAgent(agent);
  const page = await open({ 'GET /api/config': () => config, 'PUT /api/latere/connection': connect }, {}, config);
  await unfold('Latere');
  return { ...page, sent: () => page.server.sent('PUT /api/latere/connection'), becomes: (is: HostedAgent) => { config = withAgent(is); } };
}
const agentSwitch = () => control('Agent', card('Latere'));
const isOn = () => agentSwitch().getAttribute('aria-checked') === 'true';
const question = () => document.querySelector<HTMLElement>('[role="dialog"]');

it('connects the computer with a switch, once the person has agreed to what that allows', async () => {
  const off: HostedAgent = { ready: false, connection: 'off', missing: 'The agent of latere.ai cannot use this computer yet. Connect it in Settings › Models.' };
  const { sent, becomes } = await agentAt(off, ({ on, consent }) => {
    if (on && consent !== TERMS.consent) return { terms: TERMS };
    becomes(on ? { ready: true, connection: 'kept' } : off);
    return {};
  });
  expect(isOn()).toBe(false);
  expect(text(card('Latere')), 'the switch says it').not.toContain('cannot use this computer yet');
  await press('Agent', card('Latere'));
  expect(text(question()!)).toContain('in these folders only: ~/.latere/worktrees (read-write)');
  expect(text(question()!)).toContain('these hosts only: github.comA host that accepts writes');
  await press('Cancel', question()!);
  expect([question(), isOn(), state('Latere')]).toEqual([null, false, '']);
  await press('Agent', card('Latere'));
  await press('Connect', question()!);
  expect([question(), isOn(), state('Latere')]).toEqual([null, true, 'Connected']);
  await press('Agent', card('Latere'));
  expect(isOn()).toBe(false);
  expect(sent()).toEqual([{ on: true, consent: '' }, { on: true, consent: '' }, { on: true, consent: 'sha256:1' }, { on: false, consent: '' }]);
});

it('says why the computer is not connected, where the person has pressed', async () => {
  let refuses = true;
  await agentAt({ ready: false, connection: 'off' }, ({ consent }) => {
    if (refuses) return new Refusal(422, 'The latere command is not installed.', 'latere_command_missing');
    if (consent) return new Refusal(422, 'This account has no room for another computer. Remove one at latere.ai, then try again.', 'latere_too_many_computers');
    return { terms: TERMS };
  });
  await press('Agent', card('Latere'));
  expect([isOn(), question(), alerts()]).toEqual([false, null, ['The connection was not changed. The latere command is not installed.']]);
  refuses = false;
  await press('Agent', card('Latere'));
  await press('Connect', question()!);
  expect(text(question()!)).toContain('This account has no room for another computer.');
  expect(alerts()).toHaveLength(1);
});

it('has no switch for a server that cannot connect the computer, and says who does', async () => {
  const { becomes } = await agentAt({ ready: false, missing: 'Install the latere command to connect this computer.', page: 'https://github.com/latere-ai/latere-cli#install' });
  expect(() => agentSwitch()).toThrow();
  expect(control('Install latere').getAttribute('href')).toBe('https://github.com/latere-ai/latere-cli#install');
  becomes({ ready: true, connection: 'another' });
  await press('Check the agent');
  expect(isOn()).toBe(false);
  expect(text(card('Latere'))).toContain('Connected by another program.');
  expect(() => control('Check the agent')).toThrow();
});

it('has one model for all work, which is saved at once', async () => {
  const { saved } = await open();
  const rows = () => [...document.querySelectorAll('section[aria-label="Models"] .row')].map(textsIn);
  expect(rows()).toEqual(['Default Auto', 'Key storage Settings file']);
  await press(/^Default model/);
  await press('Older');
  await press('Opus 4.6');
  expect(control(/^Default model/).title).toContain('Opus 4.6');
  await press(/^Default model/);
  await press('Older');
  await fill(fieldNamed('Search or enter a model'), 'claude/a-model-of-mine');
  await key(fieldNamed('Search or enter a model'), 'Enter');
  expect(control(/^Default model/).title).toContain('a-model-of-mine');
  expect(saved()).toEqual([{ model: 'claude-opus-4-6' }, { model: 'claude/a-model-of-mine' }]);
});

it('has another model for reviews and titles only where somebody has chosen one, with the way back', async () => {
  const { saved } = await open({}, { review_model: 'gpt-5', small_model: 'claude/a-model-of-mine' });
  const rows = () => [...document.querySelectorAll('section[aria-label="Models"] .row')].map(textsIn);
  expect(rows()).toEqual(['Default Auto', 'Key storage Settings file', 'Reviews GPT-5 Reset', 'Titles a-model-of-mine Reset']);
  await press('Reset Reviews');
  await press('Reset Titles');
  expect(saved()).toEqual([{ review_model: '' }, { small_model: '' }]);
  expect(rows()).toEqual(['Default Auto', 'Key storage Settings file']);
});

it('sends only what was changed', async () => {
  const { saved } = await open();
  await unfold('Claude');
  await fill(field('Claude', 'URL'), 'https://models.example.com');
  await fill(field('Claude', 'Key'), ' sk-new ');
  await press('Save Claude');
  expect(saved()).toEqual([{ api_key: 'sk-new', base_url: 'https://models.example.com' }]);
  expect(() => control('Save Claude')).toThrow();
  // The key is not kept on the page.
  expect(field('Claude', 'Key').value).toBe('');
});

it('takes an address away with an empty field, and leaves a stored key alone', async () => {
  const { saved } = await open({}, { base_url: 'https://models.example.com' });
  await unfold('Claude');
  await fill(field('Claude', 'Key'), 'x');
  await fill(field('Claude', 'Key'), '');
  await fill(field('Claude', 'URL'), '');
  await press('Save Claude');
  expect(saved()).toEqual([{ base_url: '' }]);
});

it('keeps what is typed for one account while another is saved', async () => {
  const { saved } = await open();
  await unfold('Claude', 'Grok Build');
  await fill(field('Grok Build', 'Key'), 'key-1');
  await fill(field('Claude', 'Token'), 'token-1');
  await press('Save Claude');
  expect(saved()).toEqual([{ oauth_token: 'token-1' }]);
  expect(field('Grok Build', 'Key').value).toBe('key-1');
});

it.each([
  ['Key', 'not a key', 'The key cannot contain spaces.'],
  ['URL', 'http://example.com', 'Enter a URL that starts with https://.'],
])('refuses %s "%s" beside the field', async (label, typed, says) => {
  await open();
  await unfold('Claude');
  await fill(field('Claude', label), typed);
  expect(alerts()).toEqual([says]);
  expect((control('Save Claude') as HTMLButtonElement).disabled).toBe(true);
  await press('Discard the changes to Claude');
  expect(alerts()).toEqual([]);
});

it('says why saving failed and keeps what was typed', async () => {
  await open({ 'PUT /api/env': new Refusal(500, 'The keyring is locked.') });
  await unfold('Grok Build');
  await fill(field('Grok Build', 'Key'), 'key-1');
  await press('Save Grok Build');
  expect(alerts()).toEqual(['The changes were not saved. The keyring is locked.']);
  expect(field('Grok Build', 'Key').value).toBe('key-1');
});

it('tests what is typed before it is saved, and says so beside it', async () => {
  const { server, saved } = await open({
    'POST /api/env/test': (body: { account: string }) => (body.account === 'claude'
      ? { works: true, answer: 'PASS' }
      : { works: false, answer: 'The key was refused.' }),
  });
  await unfold('Claude', 'Grok Build');
  await fill(field('Claude', 'Key'), 'sk-new');
  await press('Test Claude');
  await fill(field('Grok Build', 'Key'), 'key-1');
  await press('Test Grok Build');
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude', api_key: 'sk-new' }, { account: 'grok', xai_api_key: 'key-1' }]);
  expect(text(card('Claude').querySelector('footer')!)).toContain('Test passed');
  expect(alerts()).toEqual(['The test failed. The key was refused.']);
  expect(saved()).toEqual([]);
  // The agents still use what is saved.
  expect(state('Claude')).toBe('Connected');
  expect(state('Grok Build')).toBe('');
});

it('takes the result of a test away once something else is typed', async () => {
  await open({ 'POST /api/env/test': { works: true, answer: 'PASS' } });
  await unfold('Claude');
  await fill(field('Claude', 'Key'), 'sk-new');
  await press('Test Claude');
  expect(text(card('Claude'))).toContain('Test passed');
  await fill(field('Claude', 'Key'), 'sk-other');
  expect(text(card('Claude'))).not.toContain('Test passed');
  await press('Discard the changes to Claude');
  expect(card('Claude').querySelector('footer')).toBeNull();
});

it('keeps what is typed while the account is saved', async () => {
  let answer = () => {};
  const { server } = await open({ 'PUT /api/env': () => new Promise<void>((done) => { answer = done; }), 'POST /api/env/test': { works: true } });
  await unfold('Claude');
  await fill(field('Claude', 'Key'), 'sk-new');
  await press('Save Claude');
  await fill(field('Claude', 'Token'), 'token-1');
  answer();
  await settle();
  expect(field('Claude', 'Key').value).toBe('');
  expect(field('Claude', 'Token').value).toBe('token-1');
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude' }]); // only what is saved is tested by itself
});

it('saves the place of the keys at once, and keeps the stored one when that fails', async () => {
  const { saved } = await open({ 'PUT /api/env': (body: { secret_store?: string }) => (body.secret_store ? new Refusal(500, 'Unlock the keyring.') : null) });
  await press('Key storage');
  await press('System keyring');
  expect(saved()).toEqual([{ secret_store: 'keyring' }]);
  expect(alerts()).toEqual(['The setting was not saved. Unlock the keyring.']);
  expect(control('Key storage').textContent).toContain('Settings file');
});

it('asks before the page is left with something unsaved', async () => {
  const { router } = await open();
  await unfold('Claude');
  await fill(field('Claude', 'Token'), 'token-1');
  const leaving = router.push('/board');
  await settle();
  const dialog = useDialogStore();
  expect(dialog.active?.title).toBe('Discard changes?');
  dialog.dismiss();
  await leaving;
  expect(router.currentRoute.value.path).toBe('/settings');
  await press('Discard the changes to Claude');
  await router.push('/board');
  expect(router.currentRoute.value.path).toBe('/board');
});

it.each<[Partial<AccountSignIn>, string, string, string, string?]>([
  [{ by: 'sign_in', signed_in: true, email: 'mara@example.com', plan: 'max' }, 'Connected', 'mara@example.com · Max', 'Reconnect Claude'],
  [{ by: 'sign_in', signed_in: true, plan: 'a new one' }, 'Connected', 'Signed in', 'Reconnect Claude'],
  [{ by: 'none' }, '', '', 'Sign in with Claude'],
  [{ by: 'token' }, '', 'Saved token', 'Sign in with Claude', 'Signing in replaces it'],
  [{ by: 'key', signed_in: true }, '', 'Saved key', 'Reconnect Claude', 'Remove it to use your sign-in'],
  [{ by: 'shell' }, '', 'Environment key', 'Sign in with Claude'],
  [{ by: 'command' }, '', 'Claude Code key', 'Sign in with Claude', 'Takes precedence over a sign-in'],
])('says in one word that an account is connected, and with what its agents get in, %o', async (is, word, uses, offers, and) => {
  await open({ 'GET /api/auth/claude/status': { state: 'none', command: 'claude auth login', ...is } });
  expect(state('Claude')).toBe(word);
  expect(row('Claude')).toBe(['Claude', uses, word].filter(Boolean).join(' '));
  expect(() => control(offers, card('Claude')), 'the rest is behind the row').toThrow();
  await unfold('Claude');
  expect(card('Claude').querySelector('.row-main .row-help')?.textContent?.trim(), 'a second line only for what a sign-in changes').toBe(and);
  expect(control(offers, card('Claude'))).toBeTruthy();
  expect(card('Claude').textContent!.includes('Test')).toBe(is.by !== 'none');
});

it('says what the last test has found, of every account', async () => {
  const server = remembers({ claude: {}, openai: { works: false, answer: 'The key was refused.' }, grok: {}, others: { works: false } }, allReady().models);
  await open({}, { openai_api_key: 'sk-o...1234' }, server);
  expect(['Claude', 'OpenAI', 'Grok Build', 'Other providers'].map(state)).toEqual(['Connected', 'Not working', 'Connected', 'Not working']);
  expect(alerts()).toEqual([]);
  await unfold('Claude', 'OpenAI', 'Grok Build', 'Other providers');
  for (const name of ['Claude', 'OpenAI', 'Grok Build', 'Other providers']) expect(text(card(name))).toContain('Tested 4m ago');
  expect(alerts()).toEqual(['The key was refused.', 'The agent did not respond.']);
});

it.each<[string, Partial<EnvConfig>, string]>([
  // Somebody has signed out in a terminal since.
  ['at the provider', {}, ''],
  // Such a server can do without a key.
  ['at another address', { base_url: 'https://models.example.com' }, 'Connected'],
])('knows what a test is worth when nobody is signed in, %s', async (_, env, word) => {
  await open({ 'GET /api/auth/claude/status': { state: 'none', by: 'none', command: 'claude auth login' } }, { api_key: '', ...env }, remembers({ claude: {} }));
  expect(state('Claude')).toBe(word);
});

it('does not count a key of the terminal that agents cannot use', async () => {
  await open({ 'GET /api/auth/openai/status': { state: 'none', by: 'shell', command: 'codex login' } });
  expect(row('OpenAI')).toBe('OpenAI');
});

it('says that it is testing, and then what came of it', async () => {
  let config = settingsWith();
  const test = later<AccountTestResponse>();
  const { server } = await open({ 'GET /api/config': () => config, 'POST /api/env/test': () => test.answer });
  await unfold('Claude');
  await press('Test Claude');
  expect(state('Claude')).toBe('Testing…');
  expect((control('Reconnect Claude', card('Claude')) as HTMLButtonElement).disabled).toBe(true);
  config = remembers({ claude: { works: false, answer: 'Invalid API key' } });
  test.give({ works: false, answer: 'Invalid API key', at: '' });
  await settle();
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'claude' }]);
  expect(state('Claude')).toBe('Not working');
  expect(alerts()).toEqual(['Invalid API key']);
});

it('says that a test did not run', async () => {
  await open({ 'POST /api/env/test': new Refusal(500, 'The disk is full.') });
  await unfold('Other providers');
  await press('Test Other providers');
  expect(alerts()).toEqual(['The test did not run. The disk is full.']);
  expect(state('Other providers')).toBe('');
});

it('tests an account once its key is saved', async () => {
  let config = settingsWith();
  const { server, saved } = await open({
    'GET /api/config': () => config,
    'POST /api/env/test': () => { config = remembers({ grok: {} }); return { works: true }; },
  });
  await unfold('Grok Build');
  await fill(field('Grok Build', 'Key'), 'key-1');
  await press('Save Grok Build');
  expect(saved()).toEqual([{ xai_api_key: 'key-1' }]);
  expect(server.sent('POST /api/env/test')).toEqual([{ account: 'grok' }]); // what is saved
  expect(state('Grok Build')).toBe('Connected');
});

it('tests nothing while there is no way in', async () => {
  const { server } = await open({ 'GET /api/auth/claude/status': { state: 'none', by: 'none', command: 'claude auth login' } }, { api_key: '' });
  await unfold('Claude');
  await fill(field('Claude', 'URL'), 'https://models.example.com');
  await press('Save Claude');
  expect(state('Claude')).toBe('');
  expect(server.sent('POST /api/env/test')).toEqual([]);
});

it('has the fields of an account behind its row, and keeps what is typed when it is closed', async () => {
  await open();
  expect(card('Claude').querySelector('input')).toBeNull();
  await unfold('Claude');
  expect([...card('Claude').querySelectorAll('label')].map(text)).toEqual(['Key', 'Token', 'URL']);
  expect([...card('Claude').querySelectorAll('input')].map((i) => i.placeholder)).toEqual(['Saved: sk-a...1234', 'From claude setup-token', 'https://api.anthropic.com']);
  await fill(field('Claude', 'Token'), 'token-1');
  await unfold('Claude');
  expect(field('Claude', 'Token').closest<HTMLElement>('.open-row__more')!.style.display).toBe('none');
  expect(state('Claude')).toBe('Not saved');
  await unfold('Claude');
  expect(field('Claude', 'Token').value).toBe('token-1');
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
  control('Claude', card('Claude')).click();
  await wait(0);
  control('Reconnect Claude', card('Claude')).click();
  await wait(50);
  expect(server.sent('POST /api/auth/claude/start')).toHaveLength(1);
  expect(state('Claude')).toBe('Signing in…');
  expect(text(card('Claude'))).toContain('Browser opened');
  // The person agrees there.
  is = { state: 'none', by: 'sign_in', signed_in: true, email: 'mara@example.com', command: 'claude auth login' };
  config = settingsWith();
  await wait(4100);
  expect(state('Claude')).toBe('Testing…');
  config = remembers({ claude: {} });
  test.give({ works: true, at: '' });
  await wait(5000);
  expect(state('Claude')).toBe('Connected');
  expect(text(card('Claude'))).toContain('mara@example.com');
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
  await unfold('OpenAI');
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
  await unfold('Claude', 'OpenAI');
  expect(alerts()).toEqual(['The sign-in timed out after 10 minutes. Try again.']);
  await press('Reconnect OpenAI', card('OpenAI'));
  expect(alerts()).toContain('The sign-in did not start. The program that signs in is not installed.');
});

it('offers no sign-in while another address is used', async () => {
  await open({ 'GET /api/auth/claude/status': { state: 'none', by: 'none', command: 'claude auth login' } }, { base_url: 'https://models.example.com' });
  await unfold('Claude');
  expect(row('Claude')).toContain('No key');
  expect(() => control(/^Sign in/, card('Claude'))).toThrow();
});

it('takes a saved key away after a question, and asks again with what the agents get in', async () => {
  let is: AccountSignIn = { state: 'none', by: 'key', signed_in: true, command: 'claude auth login' };
  const { saved } = await open({ 'GET /api/auth/claude/status': () => is });
  await unfold('Claude');
  expect(() => control('Remove token')).toThrow(); // none is saved
  await press('Remove API key');
  const dialog = useDialogStore();
  expect(dialog.active?.title).toBe('Remove API key?');
  dialog.dismiss();
  await settle();
  expect(saved()).toEqual([]);
  await press('Remove API key');
  is = SIGNED_IN;
  dialog.accept();
  await settle();
  expect(saved()).toEqual([{ remove: ['api_key'] }]);
  expect(text(card('Claude'))).toContain('Signed in');
});
