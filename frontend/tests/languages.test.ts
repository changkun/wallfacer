// Every text of the console has its entry in every table, and no table has another one. The
// folders are translated one after the other: FINISHED names those that are.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { allTexts, folderOf, textsOf } from '../scripts/i18n/messages';
import { NAMES, neededOf, PLAIN, plainOf, tablesOf } from '../scripts/i18n/tables';
import { LANGUAGES } from '../src/i18n';

/** A folder of src/ with a "/" at its end, or a file. It goes away once it has every folder. */
const FINISHED = [
  'agents/',
  'analytics/',
  'api/',
  'attachments/',
  'comments/',
  'hooks/',
  'demo/',
  'docs/LocalDocsPage.vue',
  'inbox/',
  'landing/',
  'board/',
  'chat/',
  'lib/',
  'preview/',
  'recording/',
  'models/',
  'rules/',
  'settings/',
  'production/',
  'routines/',
  'schedule/',
  'server/',
  'files/',
  'notes/',
  'plan/',
  'projects/',
  'settings/AppearanceTab.vue',
  'settings/SettingsPage.vue',
  'shell/',
  'steps/',
  'shipping/',
  'stores/',
  'task/',
  'team/',
  'terminal/',
  'ui/',
  'whiteboard/',
];
const isFinished = (file: string) => FINISHED.some((done) => (done.endsWith('/') ? file.startsWith(done) : file === done));

const texts = allTexts();
const placesOf = (text: string) => [...text.matchAll(/\{\d+\}/g)].map(([place]) => place).sort();
const at = ({ file, line }: { file: string; line: number }) => `${file}:${line}`;

it('names only folders and files that have texts as finished', () => {
  const files = [...new Set([...texts.asked, ...texts.plain].map(({ file }) => file))];
  expect(FINISHED.filter((done) => !files.some((file) => file.startsWith(done)))).toEqual([]);
});

it('looks up nothing but texts that stand in the source', () => {
  expect(texts.unknown.map((u) => `${at(u)} ${u.text}`)).toEqual([]);
});

it('has every text of a finished folder looked up', () => {
  const left = plainOf(texts).filter(({ file }) => isFinished(file));
  expect(left.map((l) => `${at(l)} ${l.text}`), 'put it in t(), or into scripts/i18n/plain.txt when no person reads it').toEqual([]);
});

it('has no exception that nothing needs any more', () => {
  const said = new Set([...texts.asked.map(({ key }) => key), ...texts.plain.map(({ text }) => text)]);
  expect(NAMES.filter((name) => !said.has(name)), 'names.txt').toEqual([]);
  const plain = new Set(texts.plain.map(({ file, text }) => `${file}: ${text}`));
  expect(PLAIN.filter((line) => !plain.has(line)), 'plain.txt').toEqual([]);
});

/** Words that these pages do not use: what Wallfacer does not have, "you" as in a letter, and signs. */
const NOT_SAID: Record<string, RegExp> = { zh: /容器|沙箱|您|！|—|[\p{Script=Han}][A-Za-z0-9]|[A-Za-z0-9][\p{Script=Han}]|[\p{Script=Han}][,;:?!]/u };

describe.each(Object.keys(LANGUAGES).filter((name) => name !== 'en'))('the tables of %s', async (language) => {
  const tables = await tablesOf(language);
  const entries = tables.flatMap(({ name, table }) => Object.entries(table).map(([key, text]) => ({ name, key, text })));
  const ofPages = entries.filter(({ name }) => name !== 'answers');
  const needed = neededOf(language, texts.asked);

  it('have every text of a finished folder', () => {
    const has = new Set(entries.map(({ key }) => key));
    const missing = [...needed].filter(([key, { files }]) => !has.has(key) && [...files].some(isFinished));
    expect(missing.map(([key, { files }]) => `${key} (${[...files].join(', ')})`), `bun run texts ${language} <folder>`).toEqual([]);
  });

  it('have no text that no page asks for', () => {
    expect(ofPages.filter(({ key }) => !needed.has(key)).map(({ name, key }) => `${name}.ts: ${key}`)).toEqual([]);
  });

  it('have a text once: in the table of its folder, or in shared.ts when several folders have it', () => {
    const wrong = ofPages.filter(({ name, key }) => {
      const folders = needed.get(key)?.folders ?? new Set([name]);
      return folders.size > 1 ? name !== 'shared' : !folders.has(name);
    });
    expect(wrong.map(({ name, key }) => `${name}.ts: ${key} is of ${[...needed.get(key)!.folders].join(', ')}`)).toEqual([]);
    expect(entries.filter(({ key }, i) => entries.findIndex((e) => e.key === key) !== i).map(({ name, key }) => `${name}.ts: ${key}`), 'in another table too').toEqual([]);
  });

  it('are all part of the language', async () => {
    const whole = await LANGUAGES[language as keyof typeof LANGUAGES].table();
    expect(entries.filter(({ key, text }) => whole[key] !== text).map(({ name, key }) => `${name}.ts: ${key}`)).toEqual([]);
  });

  it('have the places of the English text', () => {
    expect(entries.filter(({ key, text }) => placesOf(key).join() !== placesOf(text).join()).map(({ key, text }) => `${key} → ${text}`)).toEqual([]);
  });

  it('keep to the way in which the language is written here', () => {
    expect(entries.filter(({ text }) => NOT_SAID[language]?.test(text)).map(({ text }) => text)).toEqual([]);
  });

  it('have the sentences of the server word for word', () => {
    const server = join(import.meta.dirname, '../../internal/');
    const said = (readdirSync(server, { recursive: true, encoding: 'utf8' })).filter((p) => p.endsWith('.go') && !p.endsWith('_test.go')).map((p) => readFileSync(`${server}${p}`, 'utf8').replace(/"\s*\+\s*"/g, '')).join('\n');
    expect(entries.filter(({ name, key }) => name === 'answers' && !said.includes(JSON.stringify(key))).map(({ key }) => key)).toEqual([]);
  });
});

describe('the search for texts', () => {
  const find = (code: string, file = 'board/x.ts') => {
    const { asked, plain, unknown } = textsOf(file, code);
    return { asked: asked.map(({ key, line }) => `${line} ${key}`), plain: plain.map(({ text }) => text), unknown: unknown.map(({ text }) => text) };
  };

  it('finds what a script looks up, with its meaning and both forms', () => {
    expect(find("t('Inbox');\nt('Open', { as: 'state' });\ntn(n, '{0} task', '{0} tasks', t('All'));").asked).toEqual(['1 Inbox', '2 Open|state', '3 {0} task', '3 {0} tasks', '3 All']);
    expect(find('t(name); tn(n, one, many)').unknown).toEqual(['t(name)', 'tn(n, one, many)']);
  });

  it('finds what a page looks up in its script and in its template', () => {
    const page = "<script setup lang=\"ts\">\nconst a = t('One');\n</script>\n<template>\n  <p :title=\"on ? t('Two') : undefined\">Three {{ n }}</p>\n</template>";
    expect(find(page, 'board/X.vue').asked.sort()).toEqual(['2 One', '5 Three {0}', '5 Two']);
  });

  it.each([
    ["const tab = { id: 'inbox', label: 'inbox' }", ['inbox']],
    ["toast('The task was not saved.')", ['The task was not saved.']],
    ['const line = `${n} running`', ['… running']],
    ["const said = failed ? 'Failed' : 'Not started'", ['Failed', 'Not started']],
    ["plural(n, 'task')", ["plural(n, 'task')"]],
    ["if (key === 'Enter' || state === 'done') go('/board')", []],
    ["request('GET', '/api/tasks'); const color = 'var(--err)'; const c = { class: 'btn quiet' }", []],
    ["import x from './Some thing'; type A = 'New task' | 'Other'; console.warn('No such thing.')", []],
  ])('tells of a text that is not looked up: %s', (code, plain) => {
    expect(find(code).plain).toEqual(plain);
  });

  it('takes a file for one of its first folder', () => {
    expect(['settings/workspace/NewFolder.vue', 'App.vue'].map(folderOf)).toEqual(['settings', 'shared']);
  });
});
