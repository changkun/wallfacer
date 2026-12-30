import { expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import ts from 'typescript';
import { parse } from 'vue/compiler-sfc';

// A label is one word where its place says the rest: "Delete" in the menu of a task, "Tasks"
// below the heading "Parallel". Two are the most, but for the labels in longLabels.txt, each
// of which was looked at. What a control shows of its data does not count.

const MOST_WORDS = 2;
const SOURCE = join(import.meta.dirname, '../src');
const known = readFileSync(join(import.meta.dirname, 'longLabels.txt'), 'utf8').split('\n').filter((l) => l && !l.startsWith('#'));

const PRESSED = /<(button|RouterLink|a|summary|h1|h2|h3|legend|th|label)\b(?:[^>"]|"[^"]*")*>(.*?)<\/\1>/gs;
const OWN_PART = /<(?:AppSwitch|AppSelect|AppDialog|SettingsCard|NumberSetting|AppPanel)\b((?:[^>"]|"[^"]*")*)>/g;
const ROW = /class="row-title[^"]*"[^>]*>([^<]*)</g;
const IN_CODE = /\b(?:label|title|verb|heading): (?:t\()?'([^']+)'/g;

const matches = (text: string, form: RegExp, group: number) => [...text.matchAll(form)].map((m) => m[group]!);

function labels(path: string): string[] {
  const text = readFileSync(join(SOURCE, path), 'utf8');
  if (path.endsWith('.ts')) return matches(text, IN_CODE, 1);
  // {{ t('Open', { as: 'state' }) }} is the label Open.
  const page = text.slice(text.indexOf('<template>'), text.lastIndexOf('</template>')).replace(/\{\{ t\('([^']+)'(?:, \{ as: '[^']+' \})?\) \}\}/g, '$1');
  const given = matches(page, OWN_PART, 1).flatMap((part) => matches(part, /(?<![:\w-])(?:label|title|verb)="([^"]*)"/g, 1));
  const shown = [...matches(page, PRESSED, 2), ...matches(page, ROW, 1)].map((t) => t.replace(/<[^>]+>/g, ' ').replace(/\{\{.*?\}\}/gs, ' '));
  return [...given, ...shown, ...matches(text.slice(0, text.indexOf('<template>')), IN_CODE, 1)];
}

const words = (label: string) => label.split(/\s+/).filter((w) => /[A-Za-z]/.test(w));

const filesIn = (folder: string) => readdirSync(folder, { recursive: true, encoding: 'utf8' }).map((p) => p.replaceAll('\\', '/'));
const files = filesIn(SOURCE).filter((p) => /\.(vue|ts)$/.test(p) && !/\.(test|gen)\.ts$/.test(p));

it('has no label of more than two words that nobody has looked at', () => {
  const long = files.flatMap((p) => labels(p).filter((l) => words(l).length > MOST_WORDS).map((l) => `${p}: ${words(l).join(' ')}`));
  expect([...new Set(long)].sort()).toEqual(known.sort());
});

// "Prompt" is a word of the trade. A person reads "Task", "Message" or "Instructions", after what
// it is there. Names in the code, addresses and keys of the storage keep it.

const OF_THE_TRADE = /(?<![\w/=<-])prompts?(?![\w/>-])/i;
const isKey = (text: string) => /^[a-z]+$/.test(text);

/** The texts in a script, with "…" for each value that is put into one. */
function textsOf(code: string): string[] {
  const found: string[] = [];
  const look = (node: ts.Node) => {
    if (ts.isStringLiteralLike(node) && !isKey(node.text)) found.push(node.text);
    if (ts.isTemplateExpression(node)) found.push([node.head.text, ...node.templateSpans.map((s) => s.literal.text)].join('…'));
    ts.forEachChild(node, look);
  };
  look(ts.createSourceFile('texts.ts', code, ts.ScriptTarget.Latest));
  return found;
}

interface Part { type: number; content?: unknown; children?: unknown[]; props?: Given[] }
interface Given { name: string; value?: { content: string }; exp?: { loc: { source: string } } }

/** What stands in a part of a template: its words, its attributes, and the texts in its expressions. */
function shownBy({ content, children = [], props = [] }: Part): string[] {
  const inside = typeof content === 'string' ? [content] : content ? textsOf(`(${(content as { loc: { source: string } }).loc.source})`) : [];
  const given = props.flatMap(({ name, value, exp }) => [
    ...(value && name !== 'class' && name !== 'ref' ? [value.content] : []), ...(exp ? textsOf(`(${exp.loc.source})`) : []),
  ]);
  return [...inside, ...given, ...(children as Part[]).flatMap(shownBy)];
}

function wordsIn(path: string): string[] {
  const text = readFileSync(join(SOURCE, path), 'utf8');
  if (!OF_THE_TRADE.test(text)) return [];
  if (path.endsWith('.ts')) return textsOf(text);
  const { script, scriptSetup, template } = parse(text).descriptor;
  return [...[script, scriptSetup].flatMap((s) => (s ? textsOf(s.content) : [])), ...(template?.ast ? shownBy(template.ast as Part) : [])];
}

const ofTheTrade = (texts: string[]) => texts.map((t) => t.trim()).filter((t) => OF_THE_TRADE.test(t));

it('calls nothing a prompt on a screen', () => {
  expect(files.flatMap((p) => ofTheTrade(wordsIn(p)).map((t) => `${p}: ${t}`))).toEqual([]);
});

it('calls nothing a prompt in the guide', () => {
  const guide = join(SOURCE, '../../docs/guide');
  const lines = (p: string) => readFileSync(join(guide, p), 'utf8').replace(/```.*?```|`[^`\n]*`/gs, '').split('\n');
  expect(filesIn(guide).filter((p) => p.endsWith('.md')).flatMap((p) => ofTheTrade(lines(p)).map((t) => `${p}: ${t}`))).toEqual([]);
});

it('gets no sentence about a prompt from the server', () => {
  const server = join(SOURCE, '../../internal');
  const FAILURE = /\b(?:newFailure|failure\.New)\([^"]*"\w+",\s*("(?:[^"\\]|\\.)*"(?:\s*\+\s*"(?:[^"\\]|\\.)*")*)/g;
  const sentences = filesIn(server).filter((p) => p.endsWith('.go') && !p.endsWith('_test.go')).flatMap((p) => matches(readFileSync(join(server, p), 'utf8'), FAILURE, 1));
  expect(sentences.length).toBeGreaterThan(100);
  expect(ofTheTrade(sentences)).toEqual([]);
});
