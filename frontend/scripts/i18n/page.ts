// Finds the texts in the template of a page and has each of them looked up in the language of
// the console. A page is written in plain English and knows nothing of this. The build uses it
// (plugin.ts), and so do the tests that compare the tables with the pages.
import { dirname, relative } from 'node:path';
import { MagicString, parse } from 'vue/compiler-sfc';
import { CONTROLS, GRAPHICS, isText, isTextProp } from './texts.ts';

/** One text for a person: what is looked up, and the line on which it stands. */
export interface Message {
  text: string;
  line: number;
}

/** The parts of the tree of a template that count here. See NodeTypes in @vue/compiler-core. */
interface Node {
  type: number;
  loc: { start: { offset: number; line: number }; end: { offset: number } };
  tag?: string;
  props?: Prop[];
  children?: Node[];
  /** The words of a text or a comment, or what stands between {{ and }}. */
  content?: string | { loc: { source: string } };
}
interface Prop extends Node {
  name: string;
  value?: { content: string };
  arg?: { content: string };
  exp?: { loc: { source: string } };
}
const [ELEMENT, TEXT, COMMENT, VALUE, ATTRIBUTE] = [1, 2, 3, 5, 6];

/** What is not in the language of the reader: code, keys, and what says that of itself. */
const AS_IT_IS = new Set(['code', 'pre', 'kbd', 'script', 'style', 'textarea']);
const isKept = (node: Node) => node.props?.some((p) => p.type === ATTRIBUTE && p.name === 'translate' && p.value?.content === 'no') || has(node, 'pre');
const has = (node: Node, directive: string) => !!node.props?.some((p) => p.type !== ATTRIBUTE && p.name === directive);

const isBlank = (text: string) => /^[ \t\r\n\f]*$/.test(text);
const startOf = (node: Node) => node.loc.start.offset;
const endOf = (node: Node) => node.loc.end.offset;

/** What the template calls. The names are not those of any variable of a page. */
const CALL = 'inLanguage';
const WORDS = 'WordsWithParts';

/** A text in JavaScript that can stand in a template and in an attribute. */
const literal = (text: string) => `'${text.replace(/[^\p{L}\p{N} .,:;!?()/{$%+*=_-]/gu, (c) => [...Array(c.length).keys()].map((i) => `\\u${c.charCodeAt(i).toString(16).padStart(4, '0')}`).join(''))}'`;
const attribute = (text: string) => text.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;');

/** A part of a line: words, or what stands in one place of the message. */
type Part = { words: string; node: Node } | { value: Node } | { nodes: Node[] };
const wordsOf = (part?: Part) => (part && 'words' in part ? part.words : undefined);

/** Whether something is drawn or pressed beside a text and is no part of the sentence. */
function isBeside(node: Node): boolean {
  if (node.type === COMMENT) return true;
  if (node.type !== ELEMENT) return false;
  if (GRAPHICS.has(node.tag!) || CONTROLS.has(node.tag!)) return true;
  // An element with nothing in it is a mark, such as a dot. What a component shows is not known here.
  if (/^[A-Z]/.test(node.tag!) || node.tag === 'slot' || node.tag === 'component') return false;
  return (node.children ?? []).every(isBeside) && !has(node, 'text') && !has(node, 'html');
}

/** The children as parts. What is chosen by v-if, v-else-if and v-else stands in one place. */
function partsOf(nodes: Node[]): Part[] {
  const parts: Part[] = [];
  for (const node of nodes) {
    const before = parts.at(-1);
    if (node.type === TEXT) parts.push({ words: node.content as string, node });
    else if (node.type === VALUE) {
      // {{ ' ' }} is a space that would be lost at the end of an element.
      const space = /^\s*(['"`]) +\1\s*$/.test((node.content as { loc: { source: string } }).loc.source);
      parts.push(space ? { words: ' ', node } : { value: node });
    } else if (before && 'nodes' in before && (node.type === COMMENT || has(node, 'else') || has(node, 'else-if') || before.nodes.every((n) => n.type === COMMENT))) before.nodes.push(node);
    else parts.push({ nodes: [node] });
  }
  return parts;
}

/** The line without what stands beside it at either end. */
function sentence(parts: Part[]): Part[] {
  const isOutside = (part: Part) => ('words' in part ? isBlank(part.words) : 'nodes' in part && part.nodes.every(isBeside));
  const from = parts.findIndex((p) => !isOutside(p));
  const to = parts.findLastIndex((p) => !isOutside(p));
  return from < 0 ? [] : parts.slice(from, to + 1);
}

/** Something in JavaScript in a template. `of` is what it is given to, and '' for {{ }}. */
export interface Expression {
  code: string;
  of: string;
  line: number;
}

export interface Rewritten {
  code: string;
  map: ReturnType<MagicString['generateMap']>;
  messages: Message[];
  expressions: Expression[];
}

/** The page with every text looked up. `folder` is that of src/i18n, seen from the disk. */
export function rewrite(source: string, file: string, folder: string): Rewritten {
  const { descriptor } = parse(source, { filename: file, sourceMap: false });
  const page = new MagicString(source);
  const messages: Message[] = [];
  const expressions: Expression[] = [];
  const used = new Set<string>();
  const { template, script, scriptSetup } = descriptor;

  const found = (text: string, node: Node) => { messages.push({ text, line: node.loc.start.line }); return text; };

  /** The calls in it are for the import, and what it says is for the tests. */
  function expression(code: string | undefined, of: string, node: Node) {
    if (!code) return;
    for (const name of OF_SCRIPTS) if (calls(name, code)) used.add(name);
    expressions.push({ code, of, line: node.loc.start.line });
  }

  function props(node: Node) {
    for (const prop of node.props ?? []) {
      if (prop.type !== ATTRIBUTE) {
        expression(prop.exp?.loc.source, prop.name === 'bind' ? prop.arg?.content ?? 'bind' : `v-${prop.name}`, prop);
        continue;
      }
      if (!prop.value || !isText(prop.value.content)) continue;
      if (!isTextProp(node.tag!, prop.name)) {
        // The tests look at it as at a text in a script, because texts.ts may lack the name.
        expression(JSON.stringify(prop.value.content), prop.name, prop);
        continue;
      }
      used.add(CALL);
      page.overwrite(startOf(prop), endOf(prop), `:${prop.name}="${CALL}(${literal(found(prop.value.content, prop))})"`);
    }
  }

  function element(node: Node, keepsWords: boolean) {
    if (isKept(node)) return;
    props(node);
    inside(node, keepsWords || AS_IT_IS.has(node.tag!));
  }

  function inside(node: Node, keepsWords: boolean) {
    let line: Node[] = [];
    const close = () => { if (!keepsWords) say(line); line = []; };
    for (const child of node.children ?? []) {
      if (child.type === ELEMENT) element(child, keepsWords);
      if (child.type === VALUE) expression((child.content as { loc: { source: string } }).loc.source, '', child);
      // What a component gets for a place with a name is not beside the rest.
      if (child.tag === 'template' && has(child, 'slot')) close();
      else line.push(child);
    }
    close();
  }

  /** Makes one message of what stands in a line, if there are words in it. */
  function say(nodes: Node[]) {
    const all = partsOf(nodes);
    const parts = sentence(all);
    if (!parts.some((p) => isText(wordsOf(p) ?? ''))) return;
    let places = 0;
    const whole = parts.map((p) => wordsOf(p) ?? `{${places++}}`).join('');
    const [before, text, after] = [/^[ \t\r\n\f]*/, /^[ \t\r\n\f]*([^]*?)[ \t\r\n\f]*$/, /[ \t\r\n\f]*$/].map((form) => { const [all_, inner] = form.exec(whole)!; return inner ?? all_; });
    found(text, (parts[0] && ('node' in parts[0] ? parts[0].node : 'value' in parts[0] ? parts[0].value : parts[0].nodes[0]))!);
    if (parts.some((p) => 'nodes' in p)) withElements(all, parts, { before, text, after });
    else withValues(parts, { before, text, after });
  }

  /** Runs {{ n }} of {{ m }} → {{ inLanguage('Runs {0} of {1}', (n), (m)) }} */
  function withValues(parts: Part[], { before, text, after }: Record<'before' | 'text' | 'after', string>) {
    used.add(CALL);
    let next = `{{ ${before && "' ' + "}${CALL}(${literal(text)}`;
    for (const part of parts) {
      const node = 'value' in part ? part.value : (part as { node: Node }).node;
      if (!('value' in part)) { page.remove(startOf(node), endOf(node)); continue; }
      page.overwrite(startOf(node), startOf(node) + 2, `${next}, (`);
      page.overwrite(endOf(node) - 2, endOf(node), ')');
      next = '';
    }
    const end = `)${after && " + ' '"} }}`;
    const last = parts.at(-1)!;
    const at = endOf('value' in last ? last.value : (last as { node: Node }).node);
    page.appendLeft(at, next + end);
  }

  /** Press <kbd>K</kbd> to search. → <WordsWithParts text="Press {0} to search."><template #p0><kbd>K</kbd></template></WordsWithParts> */
  function withElements(all: Part[], parts: Part[], { before, text, after }: Record<'before' | 'text' | 'after', string>) {
    used.add(WORDS);
    // A space between two elements on two lines is dropped, and the line is an element now.
    for (const beside of [all[all.indexOf(parts[0]) - 1], all[all.indexOf(parts.at(-1)!) + 1]]) {
      if (beside && 'words' in beside) page.overwrite(startOf(beside.node), endOf(beside.node), "{{ ' ' }}");
    }
    const [from, to] = [parts[0], parts.at(-1)!].map((p, i) => ('nodes' in p ? p.nodes.at(-i)! : 'value' in p ? p.value : p.node));
    let place = 0;
    for (const part of parts) {
      if ('words' in part) { page.remove(startOf(part.node), endOf(part.node)); continue; }
      const nodes = 'value' in part ? [part.value] : part.nodes;
      page.appendRight(startOf(nodes[0]), `<template #p${place++}>`);
      page.appendLeft(endOf(nodes.at(-1)!), '</template>');
    }
    page.prependRight(startOf(from), `${before && "{{ ' ' }}"}<${WORDS} text="${attribute(text)}">`);
    page.appendLeft(endOf(to), `</${WORDS}>${after && "{{ ' ' }}"}`);
  }

  if (template?.ast) inside(template.ast as unknown as Node, false);

  const scripts = `${script?.content ?? ''}\n${scriptSetup?.content ?? ''}`;
  for (const name of OF_SCRIPTS) if (imports(name, scripts)) used.delete(name);
  if (used.size) {
    let path = relative(dirname(file), folder).replaceAll('\\', '/');
    if (!path.startsWith('.')) path = `./${path}`;
    const line = `import { ${[...used].join(', ')} } from '${path}';`;
    if (scriptSetup) page.appendRight(scriptSetup.loc.start.offset, line);
    else page.prepend(`<script setup${script?.lang ? ` lang="${script.lang}"` : ''}>${line}</script>\n`);
  }
  return { code: page.toString(), map: page.generateMap({ source: file, includeContent: true, hires: 'boundary' }), messages, expressions };
}

/** What a script calls by itself, and a template as well. */
const OF_SCRIPTS = ['t', 'tn'];
const calls = (name: string, code: string) => new RegExp(`(?<![\\w$.])${name}\\(`).test(code);
const imports = (name: string, code: string) => new RegExp(`\\bimport\\s*\\{[^}]*\\b${name}\\b[^}]*\\}\\s*from\\s*['"][^'"]*i18n['"]`).test(code);
