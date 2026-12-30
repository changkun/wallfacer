// The language of the console. The English text in the source is the key of its translation, so a
// text is written where it is shown: t('Inbox'). Templates are written in plain English, and the
// build has their texts looked up (scripts/i18n/page.ts). See docs/internals/languages.md.
import { createTextVNode, Fragment, h, toDisplayString, type FunctionalComponent } from 'vue';
import { getStored, removeStored, setStored } from '../lib/storage';

/** The Chinese text of each English one, or of whatever language a table is for. */
export type Table = Readonly<Record<string, string>>;

/** All texts of a language, and those of them that the server says. */
interface Tables { all: Table; answers: Table }

/** `tag` is what the page and the dates of the browser are told. */
export const LANGUAGES = {
  en: { name: 'English', tag: 'en', dates: 'en-US', tables: async (): Promise<Tables> => ({ all: {}, answers: {} }) },
  zh: { name: '中文', tag: 'zh-Hans', dates: 'zh-CN', tables: async (): Promise<Tables> => { const { zh, answers } = await import('./zh'); return { all: zh, answers }; } },
} as const;
export type Language = keyof typeof LANGUAGES;

export const LANGUAGE_KEY = 'wallfacer-language';
const isLanguage = (name: unknown): name is Language => typeof name === 'string' && Object.hasOwn(LANGUAGES, name);

let table: Table = {};
let answers: Table = {};
let isFixed = false;
let wasAsked = '';
/** The language of this page. It is chosen before the console is loaded, and a change loads the page again. */
export let language: Language = 'en';

/** What the person has chosen in this browser, and undefined for the language of the browser. */
export function chosenLanguage(): Language | undefined {
  const kept = getStored(LANGUAGE_KEY);
  return isLanguage(kept) ? kept : undefined;
}

/** The first language of the browser that the console has. Every Chinese one gets the one there is. */
export function languageOf(wanted: readonly string[]): Language {
  return wanted.map((tag) => tag.toLowerCase().split('-')[0]).find(isLanguage) ?? 'en';
}

/** Keeps the choice and shows the console in it. */
export function chooseLanguage(name: Language | undefined) {
  if (name) setStored(LANGUAGE_KEY, name);
  else removeStored(LANGUAGE_KEY);
  location.reload();
}

/** Fixes the language of this page. It comes before the console is loaded, whose files look up texts while they load. */
export async function speak(name: Language = chosenLanguage() ?? languageOf(navigator.languages ?? [navigator.language])) {
  if (wasAsked && !isFixed) throw new Error(`“${wasAsked}” was looked up before the language was known`);
  isFixed = true;
  language = name;
  ({ all: table, answers } = await LANGUAGES[name].tables());
  document.documentElement.lang = LANGUAGES[name].tag;
}

/** Says which one of two meanings a text has. */
interface Meaning { as: string }
type Value = string | number | null | undefined | false;

function lookedUp(text: string, as?: string): string {
  wasAsked ||= text;
  return (as && table[`${text}|${as}`]) ?? table[text] ?? text;
}

const HAN = /\p{Script=Han}/u;
/** What stands between a character of the text and one of a value: a space between 在 and "main", none between 在 and 主. */
function between(space: string, ...sides: [string | undefined, string | undefined]): string {
  const han = sides.filter((side) => side && HAN.test(side)).length;
  if (han === 2) return '';
  return han && sides.some((side) => side && /[A-Za-z0-9]/.test(side)) ? ' ' : space;
}

const filled = (text: string, values: readonly unknown[]) => (
  values.length ? text.replace(/( ?)\{(\d+)\}( ?)/g, (all, before: string, place: string, after: string, at: number) => {
    const value = toDisplayString(values[Number(place)]);
    return between(before, text[at - 1], value[0]) + value + between(after, value.at(-1), text[at + all.length]);
  }) : text);

/**
 * A text in the language of the console: t('Inbox'), t('Runs {0} of {1}', n, all). Where the
 * same English has two meanings, the second argument says which: t('Open', { as: 'state' }).
 */
export function t(text: string, ...values: Value[] | [Meaning, ...Value[]]): string {
  const [first, ...others] = values;
  return typeof first === 'object' && first ? filled(lookedUp(text, first.as), others) : filled(lookedUp(text), values);
}

const counts = () => new Intl.NumberFormat(LANGUAGES[language].dates);
/** "1,234" */
export const inDigits = (n: number) => counts().format(n);

/** Whether this language has a form of its own for one. */
const hasOne = () => new Intl.PluralRules(LANGUAGES[language].tag).select(1) === 'one';

/** The first text for one and the second for any other number, which is {0}: tn(n, '{0} task', '{0} tasks'). */
export function tn(n: number, one: string, many: string, ...values: Value[]): string {
  return filled(lookedUp(n === 1 && hasOne() ? one : many), [inDigits(n), ...values]);
}

/** A sentence of the server with values in it, such as "The command {0} was not found.": how it is told, its key, and which of its values are names. */
interface Form { is: RegExp; key: string; names: boolean[] }
const PLACE = /\{\d+\}/;
const VALUE = '|value';
/** A value does not go on into the next sentence, but for one in quotation marks: “It is late. Go on.” */
const ANY = String.raw`((?:“[^”]*”(?!(?<=[.?!…)\x60]”) [\p{Lu}“])|(?!“[^”]*”|[.?!]”? [\p{Lu}“]).)+?)`;
const QUOTED = '((?:[^“”]|“[^“”]*”)+?)';
const own = (words: string) => words.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');

function formOf(key: string, isPlain: boolean): Form {
  const parts = key.replace(VALUE, '').split(PLACE);
  const names = parts.slice(1).map((after, i) => /[“`]$/.test(parts[i]!) && /^[”`]/.test(after));
  return { key, names, is: new RegExp(`^${parts.map((part, i) => own(isPlain ? part.replaceAll('`', '') : part) + (i in names ? (names[i] && part.endsWith('“') ? QUOTED : ANY) : '')).join('')}$`, 'su') };
}
/** Sentences that a page says too. They stand in its table. */
const OF_PAGES = ['{0} tasks created.', 'Your changes to “{0}” are in “{1}”.'];
/** Those with the most words of their own are first. */
const formsOf = (isValue: boolean, isPlain = false): Form[] => [...Object.keys(answers), ...OF_PAGES].filter((key) => key in table && PLACE.test(key) && key.endsWith(VALUE) === isValue)
  .sort((a, b) => b.replace(/\{\d+\}/g, '').length - a.replace(/\{\d+\}/g, '').length).map((key) => formOf(key, isPlain));
let forms: { sentences: Form[]; values: Form[]; plain: Form[] } | undefined;

/** The places of an English sentence of the server are numbered as they stand in it. */
function withValues(text: string, among: readonly Form[]): string | undefined {
  for (const { is, key, names } of among) {
    const values = is.exec(text)?.slice(1);
    if (values) return filled(table[key]!, values.map((value, i) => (names[i] ? value : valueOf(value))));
  }
  return undefined;
}

/** What stands as a name between marks: `src/cart.ts`, “Fix the total”. */
const isMarked = (text: string) => /^(`[^`]+`|“[^”]+”)$/.test(text);

/** The parts of a list, with a space between a Chinese word and what is not Chinese: `a.go` 和 `b.go`. */
const inARow = (parts: readonly string[]) => parts.join('').replace(/(\p{Script=Han})(?=[A-Za-z0-9`])|([A-Za-z0-9`])(?=\p{Script=Han})/gu, '$1$2 ');

/** A value in the language, such as the state of a spec or "3 commits", also in a list of them. A name stays as it is. */
function valueOf(value: string): string {
  const one = (text: string) => answers[text + VALUE] ?? (isMarked(text) ? text : withValues(text, forms!.values));
  const parts = value.split(/(, | or | and )/).map(one);
  return one(value) ?? (parts.length > 1 && parts.every((part) => part !== undefined) ? inARow(parts) : value);
}

const SENTENCES = /(?:“[^”]*”|(?!“[^”]*”).)+?(?:(?<=[.?!]”?|[…)`]”) (?=[\p{Lu}“])|$)/gsu;
/** How many sentences a table has as one text at most. */
const MOST = 4;
/** A line of a list, or about one of several specs, and the names after its sentence: "“Totals”: This spec is archived. (a, b)". */
const LINE = /^(- |“[^”]*”: |\S+\.md: )?(.*?)( \([^()]*\))?$/;

/** Sentences in the language, and nothing when one of them is not known: half of them would be in two languages. A table may have several as one text. */
function told(text: string, among: readonly Form[]): string | undefined {
  const sentences = text.match(SENTENCES) ?? [];
  const known: string[] = [];
  for (let from = 0; from < sentences.length;) {
    let to = Math.min(sentences.length, from + MOST);
    let said: string | undefined;
    for (; to > from && said === undefined; to--) {
      const several = sentences.slice(from, to).join('').trimEnd();
      said = Object.hasOwn(table, several) ? table[several] : withValues(several, among);
    }
    if (said === undefined) return undefined;
    known.push(said);
    from = to + 1;
  }
  return known.length ? known.join(t(' ', { as: 'between sentences' })) : undefined;
}

function lineTold(line: string, among: readonly Form[]): string {
  const whole = told(line, among);
  if (whole !== undefined) return whole;
  const [, before = '', sentence = '', after = ''] = LINE.exec(line) ?? [];
  const known = before || after ? told(sentence, among) : undefined;
  return known === undefined ? line : before + known + after;
}

/**
 * What the server says, which it has in English: a sentence that a table has as it is or with
 * values in it, or several of them, and each line by itself. What is not known stays as it is.
 * The Inbox and the notices have the sentences without Markdown, and get them so.
 */
export function fromServer(text: string, { as }: { as?: 'plain' } = {}): string {
  if (Object.hasOwn(table, text)) return table[text]!;
  forms ??= { sentences: formsOf(false), values: formsOf(true), plain: formsOf(false, true) };
  const among = as === 'plain' ? forms.plain : forms.sentences;
  const said = text.split('\n').map((line) => lineTold(line, among)).join('\n');
  return as === 'plain' ? said.replaceAll('`', '') : said;
}

/** What the build puts in place of a text in a template. No file imports it. @public */
export const inLanguage = (text: string, ...values: unknown[]) => filled(lookedUp(text), values);

/** What the build puts in place of a text with elements in it, each of which is the slot of its place. The page gets no element for it. @public */
export const WordsWithParts: FunctionalComponent<{ text: string }> = ({ text }, { slots }) => (
  lookedUp(text).split(/\{(\d+)\}/).map((part, i) => (i % 2 ? h(Fragment, { key: part }, slots[`p${part}`]?.()) : createTextVNode(part))));
WordsWithParts.props = ['text'];

declare module 'vue' {
  // The build imports them for a template that calls them.
  interface ComponentCustomProperties { t: typeof t; tn: typeof tn }
}
