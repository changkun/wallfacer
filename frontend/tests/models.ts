// The models that a server offers in the tests: those of Claude, Cursor and the others can be
// used, and OpenAI is not connected.
import type { ServerConfig } from '../src/api/types';

export const MODELS: ServerConfig['models'] = [
  {
    account: 'claude', label: 'Claude', ready: true, harnesses: ['claude', 'topos'],
    models: [{ id: 'opus', label: 'Opus' }, { id: 'sonnet', label: 'Sonnet' }, { id: 'claude-opus-4-6', label: 'Opus 4.6', older: true }],
  },
  {
    account: 'openai', label: 'OpenAI', ready: false, missing: 'OpenAI is not connected. Sign in or add an API key in Settings > Models.', harnesses: ['codex'], reads: true,
    models: [{ id: 'gpt-5', label: 'GPT-5' }],
  },
  { account: 'cursor', label: 'Cursor', ready: true, harnesses: ['cursor'], reads: true, models: [] },
  { account: 'others', label: 'Other providers', ready: true, harnesses: ['opencode', 'pi'], reads: true, models: [] },
];

export const settingsWith = (over: Partial<ServerConfig> = {}) => ({ models: MODELS, model: 'claude', ...over }) as ServerConfig;

/** The same with an account of OpenAI that is connected. */
export const allReady = () => settingsWith({ models: MODELS.map(({ missing: _, ...a }) => ({ ...a, ready: true })) });
