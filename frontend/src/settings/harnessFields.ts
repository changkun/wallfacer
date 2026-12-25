// What can be set for each harness. How a harness finds its sign-in without
// these is said beside them, since an empty field does not mean that it fails.
import type { EnvConfig, HarnessID } from '../api/types';
import { claudeModelsFor, codexModelsFor } from '../harness/knownModels';

export type FieldId =
  | 'oauth_token' | 'api_key' | 'base_url' | 'default_model' | 'title_model'
  | 'openai_api_key' | 'openai_base_url' | 'codex_default_model' | 'codex_title_model'
  | 'cursor_api_key';
/** What is typed and not saved yet. A field that was not touched is absent. */
export type Drafts = Partial<Record<FieldId, string>>;

export interface HarnessField {
  id: FieldId;
  label: string;
  help: string;
  /** A secret is only ever shown masked, and an empty field leaves it as it is. */
  kind: 'secret' | 'address' | 'model';
  placeholder?: string;
}
export interface HarnessSettings {
  id: HarnessID;
  about: string;
  fields: HarnessField[];
  /** Offered while the address is the provider's own. */
  signIn?: { provider: 'claude' | 'codex'; label: string; address: FieldId };
  models?: (address: string) => string[];
}

const model = (id: FieldId, name: string): HarnessField =>
  ({ id, label: 'Model', help: `For tasks that name none. Empty: the choice of ${name}.`, kind: 'model' });
const titleModel = (id: FieldId): HarnessField =>
  ({ id, label: 'Model for titles', help: 'Writes the titles of tasks. Empty: the model above.', kind: 'model' });

export const HARNESS_SETTINGS: HarnessSettings[] = [
  {
    id: 'claude',
    about: 'Without a token or a key, Claude Code uses its own sign-in on this computer.',
    signIn: { provider: 'claude', label: 'Sign in with Claude', address: 'base_url' },
    models: claudeModelsFor,
    fields: [
      { id: 'oauth_token', label: 'Sign-in token', help: 'Written by the sign-in, or by the command claude setup-token. It is used before the API key.', kind: 'secret' },
      { id: 'api_key', label: 'Anthropic API key', help: 'Topos and Pi use it too.', kind: 'secret' },
      { id: 'base_url', label: 'Address of the API', help: 'Empty: the one of Anthropic.', kind: 'address', placeholder: 'https://api.anthropic.com' },
      model('default_model', 'Claude Code'),
      titleModel('title_model'),
    ],
  },
  {
    id: 'codex',
    about: 'Without a key, Codex uses its own sign-in on this computer. A new key has to be tested once before tasks can use it.',
    signIn: { provider: 'codex', label: 'Sign in with OpenAI', address: 'openai_base_url' },
    models: codexModelsFor,
    fields: [
      { id: 'openai_api_key', label: 'OpenAI API key', help: 'Written by the sign-in, or entered here. Pi uses it too.', kind: 'secret' },
      { id: 'openai_base_url', label: 'Address of the API', help: 'Empty: the one of OpenAI. Another has to be compatible with it.', kind: 'address', placeholder: 'https://api.openai.com/v1' },
      model('codex_default_model', 'Codex'),
      titleModel('codex_title_model'),
    ],
  },
  {
    id: 'cursor',
    about: 'Without a key, Cursor uses the sign-in of the command cursor-agent login.',
    fields: [{ id: 'cursor_api_key', label: 'Cursor API key', help: 'Made in Cursor, under Settings, API Keys.', kind: 'secret' }],
  },
  {
    id: 'opencode',
    about: 'OpenCode keeps its own sign-ins. Run opencode auth login once in a terminal and choose a provider.',
    fields: [],
  },
  {
    id: 'pi',
    about: 'The coding agent Pi by earendil-works. It uses the Anthropic and OpenAI keys above. Name its model on the task, as provider/model.',
    fields: [],
  },
  {
    id: 'topos',
    about: 'Runs inside Wallfacer and needs no program of its own. It uses the Anthropic API key above; a sign-in token is not enough.',
    fields: [],
  },
];

/** What the typed text of a field changes, or undefined when it changes nothing. */
export function changeOf(field: HarnessField, env: EnvConfig, drafts: Drafts): string | undefined {
  const typed = drafts[field.id]?.trim();
  if (typed === undefined) return undefined;
  if (field.kind === 'secret') return typed || undefined;
  return typed === (env[field.id] ?? '') ? undefined : typed;
}

/** Why the text of a field cannot be used, or ''. */
export function problemOf(field: HarnessField, typed: string): string {
  if (!typed) return '';
  if (/\s/.test(typed)) return { secret: 'A key has no spaces.', address: 'An address has no spaces.', model: 'The name of a model has no spaces.' }[field.kind];
  if (field.kind === 'address' && !/^https:\/\/[^/]/i.test(typed)) return 'Enter an address that starts with https://.';
  return '';
}
