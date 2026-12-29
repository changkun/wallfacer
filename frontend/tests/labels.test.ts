import { expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

// A label is one word where its place says the rest: "Delete" in the menu of a task, "Tasks"
// below the heading "Parallel". Two are the most, but for the labels in longLabels.txt, each
// of which was looked at. What a control shows of its data does not count.

const MOST_WORDS = 2;
const SOURCE = join(import.meta.dirname, '../src');
const known = readFileSync(join(import.meta.dirname, 'longLabels.txt'), 'utf8').split('\n').filter((l) => l && !l.startsWith('#'));

const PRESSED = /<(button|RouterLink|a|summary|h1|h2|h3|legend|th|label)\b(?:[^>"]|"[^"]*")*>(.*?)<\/\1>/gs;
const OWN_PART = /<(?:AppSwitch|AppSelect|AppDialog|SettingsCard|NumberSetting|AppPanel)\b((?:[^>"]|"[^"]*")*)>/g;
const ROW = /class="row-title[^"]*"[^>]*>([^<]*)</g;
const IN_CODE = /\b(?:label|title|verb|heading): '([^']+)'/g;

const matches = (text: string, form: RegExp, group: number) => [...text.matchAll(form)].map((m) => m[group]!);

function labels(path: string): string[] {
  const text = readFileSync(join(SOURCE, path), 'utf8');
  if (path.endsWith('.ts')) return matches(text, IN_CODE, 1);
  const page = text.slice(text.indexOf('<template>'), text.lastIndexOf('</template>'));
  const given = matches(page, OWN_PART, 1).flatMap((part) => matches(part, /(?<![:\w-])(?:label|title|verb)="([^"]*)"/g, 1));
  const shown = [...matches(page, PRESSED, 2), ...matches(page, ROW, 1)].map((t) => t.replace(/<[^>]+>/g, ' ').replace(/\{\{.*?\}\}/gs, ' '));
  return [...given, ...shown, ...matches(text.slice(0, text.indexOf('<template>')), IN_CODE, 1)];
}

const words = (label: string) => label.split(/\s+/).filter((w) => /[A-Za-z]/.test(w));

it('has no label of more than two words that nobody has looked at', () => {
  const files = readdirSync(SOURCE, { recursive: true, encoding: 'utf8' }).map((p) => p.replaceAll('\\', '/'))
    .filter((p) => /\.(vue|ts)$/.test(p) && !/\.(test|gen)\.ts$/.test(p));
  const long = files.flatMap((p) => labels(p).filter((l) => words(l).length > MOST_WORDS).map((l) => `${p}: ${words(l).join(' ')}`));
  expect([...new Set(long)].sort()).toEqual(known.sort());
});
