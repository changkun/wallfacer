// The models that a person can choose, and their names. A choice is written as the server
// stores it: the name of a model, that of an account for the default one of it, both as
// account/model, or a program with a model as program:model. '' is no choice.
import type { BoardRules, ServerConfig } from '../api/types';
import { fromServer, t } from '../i18n';
import type { LogoName } from '../ui/logos';

type Settings = Pick<ServerConfig, 'models' | 'model'> | null;

/** What a task or an agent has. Both can name a program beside the model. */
export interface Chosen {
  model?: string | null;
  harness?: string | null;
}

/** The lists of the menu: the newest models, certain versions, and any model by its name with a program ("pi:"). */
export type ModelPage = 'newest' | 'older' | `${string}:`;

export interface ModelRow {
  key: string;
  label: string;
  /** The program that runs it; the first row of one has its logo and name above it. */
  group?: string;
  groupLogo?: LogoName;
  /** For a row that stands for a program or an account. */
  logo?: LogoName;
  /** In grey behind the name. */
  note?: string;
  /** Why it cannot be chosen. */
  why?: string;
  disabled?: boolean;
  /** It shows another list and chooses nothing. */
  opens?: ModelPage;
}

type Account = ServerConfig['models'][number];
type Program = Account['programs'][number];

const accounts = (settings: Settings) => settings?.models ?? [];
const DEFAULT = t('Default model');
/** What the agent at latere.ai has in the place of models. The server lists them only while it can work. */
const LEVELS: Record<string, string | undefined> = { 'latere/quick': t('Quick'), 'latere/thorough': t('Thorough'), 'latere/sustained': t('Sustained') };
/** The others have words for a name, and those are of the server. */
const labelOf = (a: Pick<Account, 'label'>) => fromServer(a.label);

/** The account that the name of a program stands for. The one of the others has several programs. */
/** What an account is called. */
export const accountName = (settings: Settings, id: string): string => {
  const account = accounts(settings).find((a) => a.account === id);
  return account ? labelOf(account) : t('Account');
};
const accountOf = (settings: Settings, program: string) => accounts(settings).find((a) => a.harnesses.some((h) => h === program));

/** A choice that names its program. Names of models can have a colon too, so it counts only behind the ID of a program. */
function pinned(settings: Settings, choice: string): { program: string; model: string } | undefined {
  const [first, ...rest] = choice.split(':');
  const program = first.trim().toLowerCase();
  return rest.length && accountOf(settings, program) ? { program, model: rest.join(':').trim() } : undefined;
}

/** What is known of a program, once for each account whose models it runs. */
const known = (settings: Settings, program: string): Program[] => accounts(settings).flatMap((a) => a.programs).filter((p) => p.id === program);

/** The program that runs the models of an account now, or the one that has to be set up for them. */
const runs = (a: Account): Program => a.programs.find((p) => p.ready) ?? a.programs[0];

/** The choice that a program stands for which a task or a file names. */
function named(settings: Settings, program: string): string {
  const account = accountOf(settings, program)?.account ?? program;
  return account === 'others' ? `${program}:` : account;
}

/** The choice in it, or ''. */
export function chosenModel(settings: Settings, { model, harness }: Chosen): string {
  const by = harness ? named(settings, harness) : '';
  return by.endsWith(':') ? by + (model ?? '') : model || by;
}

/** What a choice is called on the screen: "Opus 5.6", or "Claude" for the default model of Claude and "Pi" for that of Pi. */
export function modelName(settings: Settings, choice: string): string {
  const pin = pinned(settings, choice);
  if (pin) return pin.model ? modelName(settings, pin.model) : known(settings, pin.program)[0]?.name ?? pin.program;
  if (LEVELS[choice]) return LEVELS[choice];
  const all = accounts(settings);
  const listed = (id: string) => {
    const account = all.find((a) => a.account === id);
    return account ? labelOf(account) : all.flatMap((a) => a.models).find((m) => m.id === id)?.label;
  };
  const [account, ...rest] = choice.split('/');
  const own = rest.length && account !== 'others' && all.some((a) => a.account === account) ? rest.join('/') : choice;
  return listed(own) ?? shortModelName(own);
}

/** Whose agents read files on this computer also when they are given none: the program or the account of the choice, or every account that works. */
export function readsAnyway(settings: Settings, choice: string): string[] {
  const pin = pinned(settings, choice);
  if (pin) return known(settings, pin.program).filter((p) => p.reads).slice(0, 1).map((p) => p.name);
  const own = ownerOf(settings, choice);
  return accounts(settings).filter((a) => a.reads && (choice ? a === own : a.ready)).map(labelOf);
}

/**
 * The model that a task runs on: the chosen one, else the one of its last run, else the default
 * one. Who chose an account or a program chose no certain model, so the last run on it knows better.
 */
export function modelOfTask(settings: Settings, task: { model_override?: string | null; sandbox?: string; environment?: { model_name?: string; sandbox?: string } }): string {
  const chosen = chosenModel(settings, { model: task.model_override, harness: task.sandbox });
  const { model_name: ran, sandbox: on } = task.environment ?? {};
  const ranOnIt = !!on && [`${on}:`, accountOf(settings, on)?.account].some((it) => it === chosen);
  if (chosen && !(ran && ranOnIt)) return chosen;
  return ran || (on && named(settings, on)) || settings?.model || '';
}

/**
 * Whether tasks run on different models. An agent that begins with the default one says only at
 * its end which that is, and until then it is no other than those of its account.
 */
export function onSeveralModels(settings: Settings, tasks: readonly Parameters<typeof modelOfTask>[1][]): boolean {
  const all = [...new Set(tasks.map((task) => modelOfTask(settings, task)))];
  const begun = new Set(tasks.filter((t) => t.environment && !t.environment.model_name).map((t) => modelOfTask(settings, t)));
  return all.filter((model) => !begun.has(model) || !all.some((m) => m !== model && ownerOf(settings, m) === ownerOf(settings, model))).length > 1;
}

/** Why the rules of an organization do not allow the models of an account, or ''. */
const barred = (rules: BoardRules | null, account: string) => (rules?.rules.accounts.length && !rules.rules.accounts.some((a) => a === account) ? t('Not allowed by {0}', rules.organization) : '');

/** The makers of models by what their names have in them, for models that no list of ours has. */
const MAKERS: [RegExp, LogoName][] = [
  [/claude|anthropic|^(opus|sonnet|haiku|fable)\b/, 'claude'], [/gemini|gemma|google/, 'gemini'], [/grok|\bx-?ai\b|^composer\b/, 'grok'], [/deepseek/, 'deepseek'],
  [/kimi|moonshot/, 'kimi'], [/\bmeta\b|(?<!o)llama/, 'meta'], [/mi[sx]tral|codestral|devstral/, 'mistral'], [/qwen/, 'qwen'], [/\bglm|\bz-?ai\b/, 'zai'],
  [/gpt|codex|openai|^o\d/, 'openai'], [/openrouter/, 'openrouter'], [/opencode/, 'opencode'], [/^pi$/, 'pi'],
];
export const ACCOUNT_LOGO: Record<Account['account'], LogoName> = { latere: 'latere', claude: 'claude', openai: 'openai', grok: 'grok', others: 'several' };
/** Without the one that is a part of Wallfacer: its models are listed under the name of their account. */
const PROGRAM_LOGO: Record<string, LogoName | undefined> = { claude: 'claude', codex: 'openai', grok: 'grok', opencode: 'opencode', pi: 'pi' };

/** The account that a choice is of, as far as its name tells. */
function ownerOf(settings: Settings, choice: string): Account | undefined {
  const pin = pinned(settings, choice);
  if (pin) return accountOf(settings, pin.program);
  const all = accounts(settings);
  const by = (id: string) => all.find((a) => a.account === id);
  const [first] = choice.split('/');
  if (first !== choice) return by(first) ?? by('others');
  const maker = MAKERS.find(([name]) => name.test(choice.toLowerCase()))?.[1];
  return by(choice) ?? all.find((a) => a.models.some((m) => m.id === choice)) ?? (maker === 'claude' || maker === 'openai' || maker === 'grok' ? by(maker) : undefined);
}

/** The logo that stands for a model: of the program that was chosen for it, of the account that runs it, or of who made it. */
export function logoOf(settings: Settings, choice: string): LogoName {
  const wanted = choice || settings?.model || '';
  const pin = pinned(settings, wanted);
  if (pin) return PROGRAM_LOGO[pin.program] ?? (pin.model ? logoOf(settings, pin.model) : 'several');
  const owner = ownerOf(settings, wanted);
  if (owner && owner.account !== 'others') return ACCOUNT_LOGO[owner.account];
  return MAKERS.find(([name]) => name.test(wanted.toLowerCase()))?.[1] ?? 'several';
}

/** The logo and the name of the model of a task, where one is known. */
export function modelMark(settings: Settings, task: Parameters<typeof modelOfTask>[1]): { logo: LogoName; name: string } | undefined {
  const model = modelOfTask(settings, task);
  return model ? { logo: logoOf(settings, model), name: modelName(settings, model) } : undefined;
}

const isBuiltIn = (p: Program) => !PROGRAM_LOGO[p.id];
/** What stands over the models of an account: the program that runs them. */
const headOf = (a: Account) => (isBuiltIn(runs(a)) ? { group: labelOf(a), groupLogo: ACCOUNT_LOGO[a.account] } : { group: runs(a).name, groupLogo: PROGRAM_LOGO[runs(a).id] });
const ownDefault = (settings: Settings, a: Account): ModelRow => ({ key: a.account, label: DEFAULT, note: a.model ? modelName(settings, a.model) : undefined, ...headOf(a) });

/** The program of the other providers that runs a choice, and the model, or '' for its default one. */
function onProgram(settings: Settings, choice: string): { program: string; model: string } | undefined {
  const owner = ownerOf(settings, choice);
  if (owner?.account !== 'others') return undefined;
  return pinned(settings, choice) ?? { program: runs(owner).id, model: choice === owner.account ? '' : choice };
}

/** A row for each program of the other providers that is there. It opens the page of the program and shows what is chosen on it. */
function programRows(settings: Settings, a: Account, chosen: string): ModelRow[] {
  const now = onProgram(settings, chosen);
  return a.programs.filter((p) => p.ready).map((p) => {
    const row: ModelRow = { key: `${p.id}:`, label: p.name, logo: PROGRAM_LOGO[p.id], opens: `${p.id}:` };
    return p.id === now?.program ? { ...row, key: chosen, note: now.model ? modelName(settings, now.model) : DEFAULT } : row;
  });
}

/** An account that cannot be used, by the program that it would need. */
function lackingRow(a: Account, rule: string): ModelRow {
  const { name, id } = a.programs[0];
  const by = a.account === 'others' || isBuiltIn(a.programs[0]) ? { label: labelOf(a), logo: ACCOUNT_LOGO[a.account] } : { label: name, logo: PROGRAM_LOGO[id] };
  return { key: a.account, ...by, note: rule ? t('Not allowed') : t('Not set up'), why: rule || a.missing, disabled: true };
}

/** The first list: a few models of each program, what is chosen now, and the ways to the others. */
export function newestModels(settings: Settings, chosen: string, rules: BoardRules | null = null): ModelRow[] {
  const all = accounts(settings);
  const usable = all.filter((a) => a.ready && !barred(rules, a.account));
  const owner = ownerOf(settings, chosen);
  const rows = usable.flatMap((a): ModelRow[] => {
    if (a.account === 'others') return programRows(settings, a, chosen);
    const listed: ModelRow[] = a.models.filter((m) => !m.older).map((m) => ({ key: m.id, label: LEVELS[m.id] ?? m.label, ...headOf(a) }));
    if (!a.models.length) listed.push({ key: a.account, label: headOf(a).group, logo: headOf(a).groupLogo });
    if (owner !== a || listed.some((r) => r.key === chosen)) return listed;
    return [...listed, chosen === a.account ? ownDefault(settings, a) : { key: chosen, label: modelName(settings, chosen), ...(a.models.length ? headOf(a) : {}) }];
  });
  if (chosen && !owner) rows.unshift({ key: chosen, label: modelName(settings, chosen) });
  if (usable.some((a) => a.models.some((m) => m.older))) rows.push({ key: 'older…', label: t('Older', { as: 'models' }), opens: 'older' });
  return [...rows, ...all.filter((a) => !usable.includes(a)).map((a) => lackingRow(a, barred(rules, a.account)))];
}

/** Adds the name that was written to what was found, where no row has it. */
function orWritten(settings: Settings, rows: ModelRow[], typed: string, before = ''): ModelRow[] {
  const key = before + typed;
  if (!typed || /\s/.test(typed) || rows.some((r) => r.key === key || r.key === typed)) return rows;
  return [...rows, { key, label: t('Use “{0}”', typed), logo: logoOf(settings, key) }];
}

/** A list that is searched: every word is a part of what is found, and a name that is not in it can be used too. */
export function foundModels(settings: Settings, page: Exclude<ModelPage, 'newest'>, words: string, chosen = '', rules: BoardRules | null = null): ModelRow[] {
  const typed = words.trim();
  const wanted = typed.toLowerCase().split(/\s+/).filter(Boolean);
  const isFound = (r: ModelRow, account = '') => wanted.every((w) => [r.key, r.label, r.group, account].some((part) => part?.toLowerCase().includes(w)));
  if (page !== 'older') {
    const now = onProgram(settings, chosen);
    const model = now && `${now.program}:` === page ? now.model : undefined;
    const rows: ModelRow[] = [{ key: model === '' ? chosen : page, label: DEFAULT }];
    if (model) rows.push({ key: chosen, label: modelName(settings, model) });
    return orWritten(settings, rows.filter((r) => isFound(r)), typed, page);
  }
  const rows = accounts(settings).filter((a) => a.ready && !barred(rules, a.account) && a.models.length).flatMap((a) => [
    ownDefault(settings, a),
    ...a.models.filter((m) => m.older || wanted.length).map((m): ModelRow => ({ key: m.id, label: LEVELS[m.id] ?? m.label, ...headOf(a) })),
  ].filter((r) => isFound(r, labelOf(a))));
  return orWritten(settings, rows, typed);
}

/** Whether agents can run on anything. While the settings are not there yet, nobody is told that they cannot. */
export const someReady = (settings: Settings) => !settings || accounts(settings).some((a) => a.ready);

/** Whether agents can run on a choice, as far as the console knows. */
export function isReady(settings: Settings, choice: string): boolean {
  const pin = pinned(settings, choice);
  const programs = pin ? known(settings, pin.program) : [];
  return programs.length ? programs.some((p) => p.ready) : ownerOf(settings, choice)?.ready ?? true;
}

/**
 * A short name for a model that an agent reports or a person has written: "Opus 4.8" for
 * "claude-opus-4-8-20260101[1m]" and for "anthropic/claude-opus-4.8". Any other stays as it is,
 * without what is in brackets.
 */
export function shortModelName(raw: string): string {
  const id = raw.trim();
  const base = id.replace(/\[[^\]]*\]$/, '');
  const [, family, version] = /^(?:anthropic\/)?claude-([a-z]+)-(\d+(?:[-.]\d{1,4})*)(?:-\d{5,})?$/i.exec(base) ?? [];
  if (!family) return base || id;
  return `${family.charAt(0).toUpperCase()}${family.slice(1).toLowerCase()} ${version.replaceAll('-', '.')}`;
}
