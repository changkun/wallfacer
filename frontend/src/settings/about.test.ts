import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ServerConfig } from '../api/types';
import type { EnvConfig, NewerRelease } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import { alerts, control, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../tests/page';
import AboutCard from './AboutCard.vue';

const PAGE = 'https://github.com/changkun/wallfacer/releases/tag/v0.9.0';
const COMMAND = "curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | WALLFACER_INSTALL_DIR='/opt/tools' sh";
const NEWER: NewerRelease = { version: '0.9.0', page: PAGE, command: COMMAND };

/** A server that knows of a newer release for as long as it looks for one. */
function aServer<Call extends string>(newer: NewerRelease | undefined, over?: Answers<Call>) {
  const env: Partial<EnvConfig> = { look_for_updates: true };
  const running: Partial<ServerConfig> = { version: '0.8.0', newer };
  const server = serve({
    'GET /api/env': () => ({ ...env }),
    'PUT /api/env': (body: Partial<EnvConfig>) => { Object.assign(env, body); },
    'GET /api/config': () => ({ ...running, newer: env.look_for_updates ? running.newer : undefined }),
  }, over);
  return { ...server, running, env };
}

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
afterEach(() => { vi.unstubAllGlobals(); });
const open = () => show(AboutCard, { pinia });
const says = () => textsIn(document.body);

describe('the version', () => {
  it('has a newer one, with what is new and the command that brings it', async () => {
    const copied = vi.fn(async () => {});
    vi.stubGlobal('navigator', { clipboard: { writeText: copied } });
    aServer(NEWER);
    await open();
    expect(says()).toContain('Version 0.8.0 0.9.0 is available What\'s new Stop Wallfacer, run this command, then start it again.');
    expect(control('What\'s new').getAttribute('href')).toBe(PAGE);
    expect(says()).toContain(COMMAND);
    await press('Copy command');
    expect(copied).toHaveBeenCalledWith(COMMAND);
  });

  it('has only the page where no command can update the program', async () => {
    aServer({ version: '0.9.0', page: PAGE });
    await open();
    expect(control('What\'s new').getAttribute('href')).toBe(PAGE);
    expect(says()).not.toContain('run this');
    expect(document.querySelector('code')).toBeNull();
  });

  it('says nothing more when it is the newest', async () => {
    aServer(undefined);
    await open();
    expect(says()).toContain('Version 0.8.0 Source');
  });

  it('is the one of the server after the update, on a page that stayed open', async () => {
    vi.stubGlobal('__WALLFACER__', { serverApiKey: '', version: '0.8.0' });
    const server = aServer(NEWER);
    await open();
    expect(says()).toContain('0.9.0 is available');
    Object.assign(server.running, { version: '0.9.0', newer: undefined });
    await useConfigStore().load(); // shell/useLiveTasks.ts does so when the server is back
    await settle();
    expect(says()).toContain('Version 0.9.0 Source');
  });

  it('comes with what is known of a newer one, so that nothing moves later', async () => {
    let answer = (_: Partial<ServerConfig>) => {};
    aServer(NEWER, { 'GET /api/config': () => new Promise((resolve) => { answer = resolve; }) });
    await open();
    expect(says()).not.toContain('Source');
    answer({ version: '0.8.0', newer: NEWER });
    await settle();
    expect(says()).toMatch(/0\.9\.0 is available.*Source/);
  });
});

describe('looking for new versions', () => {
  it('has a row only where a person has switched it off, and the way back', async () => {
    const server = aServer(NEWER);
    server.env.look_for_updates = false;
    await open();
    expect(says()).toMatch(/License MIT, © 2026 Changkun Ou Updates Off Reset$/);
    expect(says()).not.toContain('is available');
    await press('Reset Updates');
    expect(server.sent('PUT /api/env')).toEqual([{ look_for_updates: true }]);
    expect(says()).not.toContain('Updates');
    expect(says()).toContain('0.9.0 is available');
  });

  it('stays as it was when the change is not saved, and says why', async () => {
    aServer(NEWER, { 'PUT /api/env': new Refusal(500, 'The disk is full.') }).env.look_for_updates = false;
    await open();
    await press('Reset Updates');
    expect(says()).toContain('Updates Off');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The setting was not saved. The disk is full.']);
  });

  it('is nothing to set in a development build, which never looks', async () => {
    aServer(undefined, { 'GET /api/config': { version: 'dev' } }).env.look_for_updates = false;
    await open();
    expect(says()).toContain('Version Development build');
    expect(says()).not.toContain('Updates');
  });

  it('leaves the version and the license there when the setting cannot be read', async () => {
    aServer(NEWER, { 'GET /api/env': new Refusal(500, 'The settings file cannot be read.') });
    await open();
    expect(alerts()[0]).toContain('The settings could not be loaded. The settings file cannot be read.');
    expect(says()).toContain('Version 0.8.0');
    expect(says()).toContain('License MIT');
  });
});
