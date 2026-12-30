// Collects every text of the console that is looked up in a table, from templates and from
// scripts, and those in scripts that look like one and are not.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import ts from 'typescript';
import { parse } from 'vue/compiler-sfc';
import { rewrite } from './page.ts';
import { isText } from './texts.ts';

const ROOT = join(import.meta.dirname, '../../');

/** A text that is looked up. The key of its entry has what it means where it could be two things. */
export interface Asked {
  key: string;
  /** From frontend/src, or demo/ for the demo of the website. */
  file: string;
  line: number;
  /** It is for one, and a language without a form for one needs no entry. */
  one?: true;
}
/** Something in a script that a person should look at. */
export interface Doubt {
  text: string;
  file: string;
  line: number;
}
export interface Texts {
  asked: Asked[];
  /** What looks like a text for a person and is not looked up. */
  plain: Doubt[];
  /** Where the text is no literal, so that no entry can be found for it. */
  unknown: Doubt[];
}

const TESTS = /\.test\.ts$/;
/** The tables, what is generated, and the list of the guide, which has every language in it. */
const NOT_READ = /^i18n\/|\.gen\.ts$|\.d\.ts$|^docs\/docIndex\.ts$/;

/** Every file that has texts. */
export function sources(): string[] {
  const within = (folder: string) => readdirSync(`${ROOT}${folder}`, { recursive: true, encoding: 'utf8' }).map((p) => p.replaceAll('\\', '/'));
  return [...within('src'), ...within('demo').filter((p) => p.endsWith('.vue')).map((p) => `demo/${p}`)].filter((p) => /\.(vue|ts)$/.test(p) && !TESTS.test(p) && !NOT_READ.test(p)).sort();
}
const pathOf = (file: string) => `${ROOT}${file.startsWith('demo/') ? '' : 'src/'}${file}`;

/** The names under which a script keeps what is shown. */
const SHOWN_AS = new Set(['label', 'title', 'text', 'none', 'help', 'heading', 'verb', 'message', 'description', 'detail', 'failed', 'placeholder', 'line', 'reason', 'hint', 'note', 'says', 'confirm', 'undo', 'empty']);
/** The names under which it keeps what only a program reads. */
const FOR_PROGRAMS = new Set(['class', 'style', 'transform', 'd', 'points', 'viewBox', 'key', 'id', 'to', 'src', 'href', 'as', 'v-on', 'v-for', 'v-slot', 'data-theme', 'rel', 'button-class', 'autocomplete', 'sizes', 'media', 'allow', 'sandbox']);
const LOOK_UP = new Set(['t', 'tn', 'fromServer', 'inLanguage']);

/** "Merge", "New task", "whisper-cli was not found.", but not "ArrowUp", "INPUT" or "GET /tasks". */
const isSentence = (text: string) => /^\p{Lu}(?:[\p{Ll}’']*|\p{Lu}+(?= \p{Ll}))(?:$|[ .…:?!,“])/u.test(text) || / .*[.…?!]$/u.test(text) || /^\p{Ll}+(?: \p{Ll}+)+$/u.test(text);
/** Whether a word stands between the values, as in `${n} running`. */
const hasWord = (between: string) => /(?:^|[ (“])(?!px\b)\p{L}{2,}(?:[ ,.:?!)”…]|$)/u.test(between);

/** The texts in one piece of code. */
function look(code: string, file: string, firstLine: number, into: Texts, of = '') {
  const tree = ts.createSourceFile('texts.ts', code, ts.ScriptTarget.Latest, true);
  const at = (node: ts.Node) => ({ file, line: firstLine + tree.getLineAndCharacterOfPosition(node.getStart(tree)).line });

  function call(node: ts.CallExpression, name: string) {
    const [first, second, third] = node.arguments;
    const text = (arg?: ts.Expression) => (arg && ts.isStringLiteralLike(arg) ? arg.text : undefined);
    if (name === 't') {
      const key = text(first);
      if (key === undefined) into.unknown.push({ text: node.getText(tree), ...at(node) });
      else into.asked.push({ key: meaningOf(second) ? `${key}|${meaningOf(second)}` : key, ...at(node) });
    }
    if (name === 'tn') {
      const [one, many] = [text(second), text(third)];
      if (one === undefined || many === undefined) into.unknown.push({ text: node.getText(tree), ...at(node) });
      else into.asked.push({ key: one, one: true, ...at(node) }, { key: many, ...at(node) });
    }
    const values = name === 't' ? node.arguments.slice(1) : name === 'tn' ? node.arguments.filter((_, i) => i !== 1 && i !== 2) : [];
    values.filter((v) => !ts.isObjectLiteralExpression(v)).forEach(visit);
  }

  function visit(node: ts.Node): void {
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node) || ts.isTypeNode(node) || ts.isTypeAliasDeclaration(node) || ts.isInterfaceDeclaration(node)) return;
    if (ts.isCallExpression(node)) {
      const name = ts.isIdentifier(node.expression) ? node.expression.text : '';
      if (LOOK_UP.has(name)) return call(node, name);
      if (/^(console\.|import$|defineProps|defineEmits)/.test(node.expression.getText(tree))) return;
      if (name === 'plural') into.plain.push({ text: node.getText(tree), ...at(node) });
    }
    if (ts.isStringLiteralLike(node) && isPlain(node.text, node)) into.plain.push({ text: node.text, ...at(node) });
    if (ts.isTemplateExpression(node)) {
      const words = [node.head.text, ...node.templateSpans.map((s) => s.literal.text)];
      if (nameOf(node) !== 'program' && (words.some(hasWord) || isSentence(words[0]!))) into.plain.push({ text: words.join('…'), ...at(node) });
    }
    ts.forEachChild(node, visit);
  }

  /** What the text is given to: 'shown' or 'program' by its name, else ''. */
  function nameOf(node: ts.Node): 'shown' | 'program' | '' {
    let child = node;
    let parent = node.parent;
    while (parent && (ts.isConditionalExpression(parent) || ts.isParenthesizedExpression(parent) || ts.isArrayLiteralExpression(parent) || (ts.isBinaryExpression(parent) && !isComparison(parent)))) [child, parent] = [parent, parent.parent];
    if (parent && ts.isBinaryExpression(parent)) return 'program';
    if (parent && (ts.isCaseClause(parent) || ts.isElementAccessExpression(parent) || ts.isLiteralTypeNode(parent))) return 'program';
    const named = parent && (ts.isPropertyAssignment(parent) || ts.isVariableDeclaration(parent)) ? (parent.name === child ? 'key' : parent.name.getText(tree)) : ts.isSourceFile(parent?.parent ?? parent ?? tree) ? of : '';
    return SHOWN_AS.has(named) ? 'shown' : FOR_PROGRAMS.has(named) ? 'program' : '';
  }

  /** Whether it is in a list of words in which another one is looked up: { week: '7 days', note: t('Until deleted') }. */
  function isBesideText(node: ts.Node): boolean {
    const list = node.parent?.parent;
    const isList = list && ts.isPropertyAssignment(node.parent) && node.parent.initializer === node && ts.isObjectLiteralExpression(list)
      && ts.isVariableDeclaration(list.parent) && /^Record<.*, string>$/.test(list.parent.type?.getText(tree) ?? '');
    return !!isList && list.properties.some((p) => ts.isPropertyAssignment(p) && ts.isCallExpression(p.initializer) && p.initializer.expression.getText(tree) === 't');
  }

  function isPlain(text: string, node: ts.Node): boolean {
    if (!isText(text) || /^[\w-]+\([^ ]*\)$/.test(text)) return false;
    const name = nameOf(node);
    return name !== 'program' && (name === 'shown' || isSentence(text) || isBesideText(node));
  }

  visit(tree);
}

const isComparison = (node: ts.BinaryExpression) => [ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.InKeyword].includes(node.operatorToken.kind);

/** The meaning in t('Open', { as: 'state' }). */
function meaningOf(arg?: ts.Expression): string | undefined {
  if (!arg || !ts.isObjectLiteralExpression(arg)) return undefined;
  const as = arg.properties.find((p): p is ts.PropertyAssignment => ts.isPropertyAssignment(p) && p.name.getText() === 'as');
  return as && ts.isStringLiteralLike(as.initializer) ? as.initializer.text : undefined;
}

export function textsOf(file: string, source = readFileSync(pathOf(file), 'utf8')): Texts {
  const texts: Texts = { asked: [], plain: [], unknown: [] };
  if (file.endsWith('.ts')) {
    look(source, file, 1, texts);
    return texts;
  }
  const { messages, expressions } = rewrite(source, pathOf(file), `${ROOT}src/i18n`);
  texts.asked.push(...messages.map(({ text, line }) => ({ key: text, file, line })));
  const { script, scriptSetup } = parse(source).descriptor;
  for (const part of [script, scriptSetup]) if (part) look(part.content, file, part.loc.start.line, texts);
  for (const { code, of, line } of expressions) if (of !== 'v-for' && of !== 'v-slot') look(of === 'v-on' ? code : `(${code})`, file, line, texts, of);
  return texts;
}

/** The first folder of a file, which is also the name of its table. */
export const folderOf = (file: string) => (file.includes('/') ? file.split('/')[0]! : 'shared');

export function allTexts(): Texts {
  const each = sources().map((file) => textsOf(file));
  return { asked: each.flatMap((e) => e.asked), plain: each.flatMap((e) => e.plain), unknown: each.flatMap((e) => e.unknown) };
}
