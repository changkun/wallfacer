// The models that a server offers in the tests: those of Claude, Cursor and the others can be
// used, and OpenAI is not connected. Every program but Codex and Pi is on the computer.
import type { ServerConfig } from '../src/api/types';

type Program = ServerConfig['models'][number]['programs'][number];
const pi: Program = { id: 'pi', name: 'Pi', ready: false };

export const MODELS: ServerConfig['models'] = [
  {
    account: 'claude', label: 'Claude', ready: true, harnesses: ['claude', 'topos'],
    programs: [{ id: 'claude', name: 'Claude Code', ready: true }, pi],
    models: [{ id: 'opus', label: 'Opus' }, { id: 'sonnet', label: 'Sonnet' }, { id: 'claude-opus-4-6', label: 'Opus 4.6', older: true }],
  },
  {
    account: 'openai', label: 'OpenAI', ready: false, missing: 'OpenAI is not connected. Sign in or add an API key in Settings › Models.', harnesses: ['codex'], reads: true,
    programs: [{ id: 'codex', name: 'Codex', ready: false, reads: true }, pi],
    models: [{ id: 'gpt-5', label: 'GPT-5' }],
  },
  { account: 'cursor', label: 'Cursor', ready: true, harnesses: ['cursor'], reads: true, models: [], programs: [{ id: 'cursor', name: 'Cursor CLI', ready: true, reads: true }] },
  { account: 'others', label: 'Other providers', ready: true, harnesses: ['opencode', 'pi'], reads: true, models: [], programs: [{ id: 'opencode', name: 'OpenCode', ready: true, reads: true }, pi] },
];

export const settingsWith = (over: Partial<ServerConfig> = {}) => ({ models: MODELS, model: 'claude', ...over }) as ServerConfig;

/** The same models where only some programs can be used. */
export const modelsOf = (...ready: Program['id'][]): ServerConfig['models'] => MODELS.map((a) => {
  const programs = a.programs.map((p) => ({ ...p, ready: ready.includes(p.id) }));
  return { ...a, programs, ready: programs.some((p) => p.ready) };
});

/** The same with an account of OpenAI that is connected, and with every program. */
export const allReady = () => settingsWith({ models: modelsOf('claude', 'codex', 'cursor', 'opencode', 'pi').map(({ missing: _, ...a }) => a) });
