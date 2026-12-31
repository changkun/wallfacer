// The computer of the demo: who is signed in on it, and which accounts are connected. The recording
// is of a server that has nobody signed in, because it is made without the network.
import type { Account } from '../src/api/types.gen';
import type { AnswerOf } from '../src/stores/call';
import { answerTo } from './answers';

/** How many tasks run at a time. */
export const PARALLEL = 5;

export const MARA: Account = {
  sub: 'mara', principal_id: 'mara', email: 'mara@example.com', name: 'Mara Lind', avatar_url: '', initials: 'ML', org_id: '', org_name: '', roles: [], orgs: [],
};

const LATERE = [
  { id: 'latere/anthropic/claude-opus-5.6', label: 'Opus 5.6' }, { id: 'latere/anthropic/claude-sonnet-5.6', label: 'Sonnet 5.6' }, { id: 'latere/openai/gpt-6.3-astra', label: 'GPT-6.3 Astra' },
];

export async function computer(): Promise<AnswerOf<'GET /api/config'>> {
  const config = await answerTo('GET /api/config', '/api/config');
  return {
    ...config, auth_enabled: true,
    models: config.models.map((of) => (of.account === 'latere' ? { ...of, ready: true, missing: undefined, models: LATERE, harnesses: ['topos'], programs: of.programs.map((p) => ({ ...p, ready: true })) } : of)),
  };
}
