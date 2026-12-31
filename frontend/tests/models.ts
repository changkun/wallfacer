// The models that a server offers in the tests: those of Claude, Grok Build and the others can be
// used, and Latere and OpenAI are not connected. Every program but Codex and Pi is on the computer.
import type { ServerConfig } from '../src/api/types';

type Program = ServerConfig['models'][number]['programs'][number];
const pi: Program = { id: 'pi', name: 'Pi', ready: false };
const topos: Program = { id: 'topos', name: 'Topos', ready: false };

export const MODELS: ServerConfig['models'] = [
  {
    account: 'latere', label: 'Latere', ready: false, missing: 'Latere is not connected. Sign in or add an API key in Settings › Models.', harnesses: [], programs: [topos],
    models: [{ id: 'latere/anthropic/claude-opus-5.6', label: 'Opus 5.6' }, { id: 'latere/openai/gpt-6.2-sol', label: 'GPT-6.2 Sol' }, { id: 'latere/zai/glm-6', label: 'zai/glm-6', older: true }],
  },
  {
    account: 'claude', label: 'Claude', ready: true, harnesses: ['claude'],
    programs: [{ id: 'claude', name: 'Claude Code', ready: true }, pi, topos],
    models: [{ id: 'opus', label: 'Opus' }, { id: 'sonnet', label: 'Sonnet' }, { id: 'claude-opus-4-6', label: 'Opus 4.6', older: true }],
  },
  {
    account: 'openai', label: 'OpenAI', ready: false, missing: 'OpenAI is not connected. Sign in or add an API key in Settings › Models.', harnesses: ['codex'], reads: true,
    programs: [{ id: 'codex', name: 'Codex', ready: false, reads: true }, pi, topos],
    models: [{ id: 'gpt-5', label: 'GPT-5' }],
  },
  { account: 'grok', label: 'Grok Build', ready: true, harnesses: ['grok'], reads: true, models: [], programs: [{ id: 'grok', name: 'Grok Build', ready: true, reads: true }] },
  { account: 'others', label: 'Other providers', ready: true, harnesses: ['opencode', 'pi', 'topos'], reads: true, models: [], programs: [{ id: 'opencode', name: 'OpenCode', ready: true, reads: true }, pi] },
];

export const settingsWith = (over: Partial<ServerConfig> = {}) => ({ models: MODELS, model: 'claude', ...over }) as ServerConfig;

/** The same models where only some programs can be used. */
export const modelsOf = (...ready: Program['id'][]): ServerConfig['models'] => MODELS.map((a) => {
  const programs = a.programs.map((p) => ({ ...p, ready: ready.includes(p.id) }));
  return { ...a, programs, ready: programs.some((p) => p.ready) };
});

/** The same with every account and every program. */
export const allReady = () => settingsWith({ models: modelsOf('claude', 'codex', 'grok', 'opencode', 'pi', 'topos').map(({ missing: _, ...a }) => a) });
