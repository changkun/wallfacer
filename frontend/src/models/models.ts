// The models that a person can choose, and their names. A choice is written as the server
// stores it: the name of a model, that of an account for the default one of it, or both as
// account/model. '' is no choice.
import type { BoardRules, ServerConfig } from '../api/types';
import type { LogoName } from '../ui/logos';

type Settings = Pick<ServerConfig, 'models' | 'model'> | null;

/** What a task or an agent has. Both can name a program, which stands for its account. */
export interface Chosen {
  model?: string | null;
  harness?: string | null;
}

/** The lists of the menu: the newest models, certain versions, and any model by its name. */
export type ModelPage = 'newest' | 'older' | 'others';

export interface ModelRow {
  key: string;
  label: string;
  /** Whose it is; the first row of an account has its logo and name above it. */
  group?: string;
  /** For a row that stands for an account. */
  logo?: LogoName;
  /** In grey behind the name. */
  note?: string;
  /** Why it cannot be chosen. */
  why?: string;
  disabled?: boolean;
  /** It shows another list and chooses nothing. */
  opens?: ModelPage;
}

const accounts = (settings: Settings) => settings?.models ?? [];

/** The choice in it, or ''. */
export function chosenModel(settings: Settings, { model, harness }: Chosen): string {
  return model || (harness && (accounts(settings).find((a) => a.harnesses.some((h) => h === harness))?.account ?? harness)) || '';
}

/** What a choice is called on the screen: "Opus 5.6", or "Claude" for the default model of Claude. */
export function modelName(settings: Settings, choice: string): string {
  const all = accounts(settings);
  const known = (id: string) => all.find((a) => a.account === id)?.label ?? all.flatMap((a) => a.models).find((m) => m.id === id)?.label;
  const [account, ...rest] = choice.split('/');
  const own = rest.length && account !== 'others' && all.some((a) => a.account === account) ? rest.join('/') : choice;
  return known(own) ?? shortModelName(own);
}

/** The accounts whose agents read files on this computer also when they are given none: that of the choice, or any that works. */
export function readsAnyway(settings: Settings, choice: string): string[] {
  const own = (a: ReturnType<typeof accounts>[number]) => a.account === choice.split('/')[0] || a.models.some((m) => m.id === choice);
  return accounts(settings).filter((a) => a.reads && (choice ? own(a) : a.ready)).map((a) => a.label);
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

type Account = ServerConfig['models'][number];

/** The makers of models by what their names have in them, for models that no list of ours has. */
const MAKERS: [RegExp, LogoName][] = [
  [/claude|anthropic|^(opus|sonnet|haiku|fable)\b/, 'claude'], [/gemini|gemma|google/, 'gemini'], [/grok|\bx-?ai\b/, 'grok'], [/deepseek/, 'deepseek'],
  [/kimi|moonshot/, 'kimi'], [/\bmeta\b|(?<!o)llama/, 'meta'], [/mi[sx]tral|codestral|devstral/, 'mistral'], [/qwen/, 'qwen'], [/\bglm|\bz-?ai\b/, 'zai'],
  [/gpt|codex|openai|^o\d/, 'openai'], [/cursor/, 'cursor'], [/openrouter/, 'openrouter'], [/opencode/, 'opencode'], [/^pi$/, 'pi'],
];
export const ACCOUNT_LOGO: Record<Account['account'], LogoName> = { claude: 'claude', openai: 'openai', cursor: 'cursor', others: 'several' };

/** The account that a choice is of, as far as its name tells. */
function ownerOf(settings: Settings, choice: string): Account | undefined {
  const all = accounts(settings);
  const by = (id: string) => all.find((a) => a.account === id);
  const [first] = choice.split('/');
  if (first !== choice) return by(first) ?? by('others');
  const maker = MAKERS.find(([name]) => name.test(choice.toLowerCase()))?.[1];
  return by(choice) ?? all.find((a) => a.models.some((m) => m.id === choice)) ?? (maker === 'claude' || maker === 'openai' ? by(maker) : undefined);
}

/** The logo that stands for a model: of the account that runs it, or of who made it. */
export function logoOf(settings: Settings, choice: string): LogoName {
  const wanted = choice || settings?.model || '';
  const owner = ownerOf(settings, wanted);
  if (owner && owner.account !== 'others') return ACCOUNT_LOGO[owner.account];
  return MAKERS.find(([name]) => name.test(wanted.toLowerCase()))?.[1] ?? 'several';
}

/** The logo and the name of the model of a task, where one is known. */
export function modelMark(settings: Settings, task: Parameters<typeof modelOfTask>[1]): { logo: LogoName; name: string } | undefined {
  const model = modelOfTask(settings, task);
  return model ? { logo: logoOf(settings, model), name: modelName(settings, model) } : undefined;
}

const ownDefault = (settings: Settings, a: Account): ModelRow => ({ key: a.account, label: 'Default model', note: a.model ? modelName(settings, a.model) : undefined, group: a.label });

/** The first list: a few models of each account, what is chosen now, and the ways to the others. */
export function newestModels(settings: Settings, chosen: string, rules: BoardRules | null = null): ModelRow[] {
  const all = accounts(settings);
  const usable = all.filter((a) => a.ready && !barred(rules, a.account));
  const owner = ownerOf(settings, chosen);
  const rows = usable.flatMap((a): ModelRow[] => {
    const listed: ModelRow[] = a.models.filter((m) => !m.older).map((m) => ({ key: m.id, label: m.label, group: a.label }));
    if (a.account === 'others') listed.push({ key: 'others…', label: a.label, logo: ACCOUNT_LOGO.others, opens: 'others' });
    else if (!a.models.length) listed.push({ key: a.account, label: a.label, logo: ACCOUNT_LOGO[a.account] });
    if (owner !== a || listed.some((r) => r.key === chosen)) return listed;
    return [...listed, chosen === a.account ? ownDefault(settings, a) : { key: chosen, label: modelName(settings, chosen), group: a.models.length ? a.label : undefined }];
  });
  if (chosen && !owner) rows.unshift({ key: chosen, label: modelName(settings, chosen) });
  if (usable.some((a) => a.models.some((m) => m.older))) rows.push({ key: 'older…', label: 'Older versions', opens: 'older' });
  const lacking = all.filter((a) => !usable.includes(a)).map((a): ModelRow => {
    const rule = barred(rules, a.account);
    return { key: a.account, label: a.label, logo: ACCOUNT_LOGO[a.account], note: rule ? 'Not allowed' : 'Not set up', why: rule || a.missing, disabled: true };
  });
  return [...rows, ...lacking];
}

/** A list that is searched: every word is a part of what is found, and a name that is not in it can be used too. */
export function foundModels(settings: Settings, page: 'older' | 'others', words: string, rules: BoardRules | null = null): ModelRow[] {
  const typed = words.trim();
  const wanted = typed.toLowerCase().split(/\s+/).filter(Boolean);
  const all = accounts(settings).filter((a) => a.ready && !barred(rules, a.account) && (page === 'others' ? a.account === 'others' : a.models.length));
  const rows = all.flatMap((a): ModelRow[] => [
    { ...ownDefault(settings, a), group: page === 'others' ? undefined : a.label },
    ...a.models.filter((m) => m.older || wanted.length).map((m) => ({ key: m.id, label: m.label, group: a.label })),
  ]).filter((r) => wanted.every((w) => [r.key, r.label, r.group].some((part) => part?.toLowerCase().includes(w))));
  if (wanted.length === 1 && !rows.some((r) => r.key === typed)) rows.push({ key: typed, label: `Use “${typed}”`, logo: logoOf(settings, typed) });
  return rows;
}

/** Whether agents can run on anything. While the settings are not there yet, nobody is told that they cannot. */
export const someReady = (settings: Settings) => !settings || accounts(settings).some((a) => a.ready);

/** Whether agents can run on a choice, as far as the console knows. */
export function isReady(settings: Settings, choice: string): boolean {
  const [account] = choice.split('/');
  return accounts(settings).find((a) => a.account === account || a.models.some((m) => m.id === choice))?.ready ?? true;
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
