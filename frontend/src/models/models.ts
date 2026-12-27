// The models that a person can choose, and their names. A choice is written as the server
// stores it: the name of a model, that of an account for the default one of it, or both as
// account/model. '' is no choice.
import type { BoardRules, ServerConfig } from '../api/types';

type Settings = Pick<ServerConfig, 'models' | 'model'> | null;

/** What a task or an agent has. Those of earlier versions can name a program, which stands for its account. */
export interface Chosen {
  model?: string | null;
  harness?: string | null;
}

export interface ModelRow {
  key: string;
  label: string;
  /** Whose it is. */
  account?: string;
  /** Why it cannot be chosen, or what it stands for. */
  hint?: string;
  disabled?: boolean;
}

const accounts = (settings: Settings) => settings?.models ?? [];

/** The choice in it, or ''. */
export function chosenModel(settings: Settings, { model, harness }: Chosen): string {
  return model || (harness && (accounts(settings).find((a) => a.harnesses?.some((h) => h === harness))?.account ?? harness)) || '';
}

/** What a choice is called on the screen: "Opus 5.6", or "Claude" for the default model of Claude. */
export function modelName(settings: Settings, choice: string): string {
  const all = accounts(settings);
  const known = (id: string) => all.find((a) => a.account === id)?.label ?? all.flatMap((a) => a.models ?? []).find((m) => m.id === id)?.label;
  const [account, ...rest] = choice.split('/');
  const own = rest.length && account !== 'others' && all.some((a) => a.account === account) ? rest.join('/') : choice;
  return known(own) ?? shortModelName(own);
}

/**
 * The model that a task runs on: the chosen one, else the one of its last run, else the default
 * one. Who chose an account chose no certain model, so the last run on it knows better.
 */
export function modelOfTask(settings: Settings, task: { model_override?: string | null; sandbox?: string; environment?: { model_name?: string; sandbox?: string } }): string {
  const chosen = chosenModel(settings, { model: task.model_override, harness: task.sandbox });
  const { model_name: ran, sandbox: on } = task.environment ?? {};
  if (chosen && !(ran && chosen === chosenModel(settings, { harness: on }))) return chosen;
  return chosenModel(settings, { model: ran, harness: on }) || settings?.model || '';
}

/** Why the rules of an organization do not allow the models of an account, or ''. */
const barred = (rules: BoardRules | null, account: string) => (rules?.rules.accounts.length && !rules.rules.accounts.some((a) => a === account) ? `Not allowed by ${rules.organization}` : '');

/** What can be chosen, of which every word of `words` is a part. A name that is not among them is the last one. */
export function modelRows(settings: Settings, words: string, rules: BoardRules | null = null): ModelRow[] {
  const typed = words.trim();
  const wanted = typed.toLowerCase().split(/\s+/).filter(Boolean);
  const rows = accounts(settings).flatMap((a): ModelRow[] => (a.ready && !barred(rules, a.account)
    ? [
      { key: a.account, label: a.label, hint: a.model ? `Its default model: ${modelName(settings, a.model)}` : 'Its default model' },
      ...(a.models ?? []).map((m) => ({ key: m.id, label: m.label, account: a.label })),
    ]
    : [{ key: a.account, label: a.label, disabled: true, hint: barred(rules, a.account) || a.missing }]))
    .filter((r) => wanted.every((w) => [r.key, r.label, r.account].some((part) => part?.toLowerCase().includes(w))));
  if (wanted.length === 1 && !rows.some((r) => r.key === typed)) rows.push({ key: typed, label: `Use “${typed}”`, hint: 'By the name that its provider has for it' });
  return rows;
}

/** Whether agents can run on anything. While the settings are not there yet, nobody is told that they cannot. */
export const someReady = (settings: Settings) => !settings || accounts(settings).some((a) => a.ready);

/** Whether agents can run on a choice, as far as the console knows. */
export function isReady(settings: Settings, choice: string): boolean {
  const [account] = choice.split('/');
  return accounts(settings).find((a) => a.account === account || a.models?.some((m) => m.id === choice))?.ready ?? true;
}

/**
 * A short name for a model that an agent reports or a person has written: "Opus 4.8" for
 * "claude-opus-4-8-20260101[1m]". Any other stays as it is, without what is in brackets.
 */
export function shortModelName(raw: string): string {
  const id = raw.trim();
  const base = id.replace(/\[[^\]]*\]$/, '');
  const [, family, version] = /^claude-([a-z]+)-(\d+(?:-\d{1,4})*)(?:-\d{5,})?$/i.exec(base) ?? [];
  if (!family) return base || id;
  return `${family.charAt(0).toUpperCase()}${family.slice(1).toLowerCase()} ${version.replaceAll('-', '.')}`;
}
