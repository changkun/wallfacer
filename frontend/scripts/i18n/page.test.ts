import { createApp, h, nextTick, reactive, type Component } from 'vue';
import * as Vue from 'vue';
import { compileScript, parse } from 'vue/compiler-sfc';
import ts from 'typescript';
import { expect, it, vi } from 'vitest';
import { rewrite } from './page';

const I18N = '/src/i18n';
const rewritten = (source: string) => rewrite(source, '/src/board/Page.vue', I18N);
const inPage = (template: string, script = '') => `<script setup lang="ts">${script}</script>\n<template>${template}</template>`;
const messages = (template: string) => rewritten(inPage(template)).messages.map((m) => m.text);

/** Our own parts, as small as they can be. */
const AppIcon: Component = { props: ['name'], setup: (p) => () => h('i', { 'data-icon': p.name }) };
const SettingsCard: Component = { props: ['title', 'help'], setup: (p, { slots }) => () => h('section', { 'aria-label': p.title, 'data-help': p.help }, [slots.head?.(), slots.default?.()]) };

/** Shows a page with the given values, and gives what is in it. */
async function shown(source: string, values: Record<string, unknown>, i18n: typeof import('../../src/i18n')) {
  const { descriptor } = parse(source);
  const { content } = compileScript(descriptor, { id: 'page', inlineTemplate: true });
  const code = ts.transpileModule(content, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
  const exported: { default?: Component } = {};
  const parts: Record<string, unknown> = { vue: Vue, values, AppIcon, SettingsCard };
  new Function('require', 'exports', code)((from: string) => (from.includes('i18n') ? i18n : from === 'vue' ? Vue : parts), exported);
  const root = document.createElement('div');
  const wrong = vi.spyOn(console, 'warn').mockImplementation(() => {});
  createApp(exported.default!).mount(root);
  await nextTick();
  expect(wrong.mock.calls.flat().join('\n')).toBe('');
  wrong.mockRestore();
  return root;
}
const htmlOf = (root: Element) => root.innerHTML.replace(/<!--.*?-->/g, '');
const SCRIPT = "import { AppIcon, SettingsCard, values } from 'parts';\nconst { n, all, name, on, kind, rows, press } = values;";

async function speaking(language: 'en' | 'zh', table: Record<string, string> = {}) {
  vi.resetModules();
  vi.doMock('../../src/i18n/zh', () => ({ zh: table, answers: {} }));
  const i18n = await import('../../src/i18n');
  await i18n.speak(language);
  return i18n;
}

const VALUES = { n: 3, all: 10, name: 'Fix the login', on: true, kind: 'b', rows: ['one', 'two'], press: () => {} };

/** Each is the template of a page, with the messages that it has. */
const PAGES: [says: string, template: string, texts: string[]][] = [
  ['a text', '<p>No tasks yet.</p>', ['No tasks yet.']],
  ['a text of several lines, with spaces around it', '<p>\n  No tasks yet.\n  Add one.\n</p>', ['No tasks yet. Add one.']],
  ['signs that mean something in the code', `<p>“It’s” a \\ back\\nslash &amp; 'quotes' "both" &lt;b&gt; \u00a0{ x }</p>`, [`“It’s” a \\ back\\nslash & 'quotes' "both" <b> \u00a0{ x }`]],
  ['a text with values', '<p>Runs {{ n }} of {{ all }}</p>', ['Runs {0} of {1}']],
  ['a value first and last', '<p>{{ n }} of {{ all }}</p>', ['{0} of {1}']],
  ['a value that calls something', '<p>By {{ name.replace(/[}]/g, "") }}, {{ on ? "a" : `b${n}` }}!</p>', ['By {0}, {1}!']],
  ['values alone', '<p>{{ n }} · {{ all }}</p>', []],
  ['an attribute', '<button title="New task" aria-label="Add" class="btn quiet" data-help="Not read">+</button>', ['New task', 'Add']],
  ['the attribute of a part of ours', '<SettingsCard title="General" help="Holds for all"><p>{{ n }}</p></SettingsCard>', ['General', 'Holds for all']],
  ['a text beside an icon', '<button><AppIcon name="add" /> New</button>', ['New']],
  ['a text before an icon', '<a>Open <AppIcon name="external" /></a>', ['Open']],
  ['an element in a text', '<p>Press <kbd>K</kbd> to search.</p>', ['Press {0} to search.']],
  ['a text inside an element inside a text', '<p>See <a href="/guide">the guide</a> for more.</p>', ['the guide', 'See {0} for more.']],
  ['a value and an element', '<p>Sign in at <b>{{ name }}</b> in {{ n }} minutes.</p>', ['Sign in at {0} in {1} minutes.']],
  ['a choice in a text', '<p>It is <b v-if="on">on</b><i v-else>off</i> now.</p>', ['on', 'off', 'It is {0} now.']],
  ['a choice of three', '<p>It is <b v-if="kind === \'a\'">first</b><b v-else-if="kind === \'b\'">second</b><b v-else>third</b>.</p>', ['first', 'second', 'third', 'It is {0}.']],
  ['a list in a text', '<p>For <b v-for="r in rows" :key="r">{{ r }}</b> only</p>', ['For {0} only']],
  ['a part that is not always there', '<p>Runs {{ n }}<template v-if="on"> of {{ all }}</template></p>', ['of {0}', 'Runs {0}{1}']],
  ['two elements on two lines', '<p>\n  <b>One</b>\n  <i>Two</i>\n</p>', ['One', 'Two']],
  ['a line with an element on a line of its own', '<p>\n  <AppIcon name="add" />\n  {{ n }} of <b>{{ all }}</b> are {{ name }}\n  <AppIcon name="close" />\n</p>', ['{0} of {1} are {2}']],
  ['a space that is written out', '<p><b>One</b>{{ \' \' }}<i>two</i> three</p>', ['One', 'two', '{0} {1} three']],
  ['code and keys', '<p><code>git push</code><kbd>Esc</kbd></p><pre>Read me</pre>', []],
  ['a name that says so', '<p translate="no">Wallfacer <b>One</b></p>', []],
  ['a part with places', '<SettingsCard title="All"><template #head>Head {{ n }}</template>Body</SettingsCard>', ['All', 'Head {0}', 'Body']],
  ['a comment beside a text', '<p><!-- why -->Text</p>', ['Text']],
];

it.each(PAGES)('finds %s, and leaves the page in English as it is', async (_, template, texts) => {
  const source = inPage(template, SCRIPT);
  const { code, messages: found } = rewritten(source);
  expect(found.map((m) => m.text).sort()).toEqual([...texts].sort());
  const english = await speaking('en');
  const [before, after] = [await shown(source, VALUES, english), await shown(code, VALUES, english)];
  expect(htmlOf(after)).toBe(htmlOf(before));
  expect(after.textContent).toBe(before.textContent);
});

it('moves the places where the other language has them, and keeps what is in them', async () => {
  const press = vi.fn();
  const values = reactive({ ...VALUES, press });
  const source = inPage('<p title="Open it">Merge <button @click="values.press()">{{ values.name }}</button> into <b v-if="values.on">main</b><i v-else>nothing</i> with {{ values.n }} commits.</p>', "import { values } from 'parts';");
  const chinese = await speaking('zh', { 'Merge {0} into {1} with {2} commits.': '把 {2} 个提交的 {0} 合并到{1}。', main: '主分支', nothing: '无', 'Open it': '打开' });
  const page = await shown(rewritten(source).code, values, chinese);
  expect(htmlOf(page)).toBe('<p title="打开">把 3 个提交的 <button>Fix the login</button> 合并到<b>主分支</b>。</p>');
  page.querySelector('button')!.click();
  expect(press).toHaveBeenCalledOnce();
  values.on = false;
  values.n = 4;
  await nextTick();
  expect(page.textContent).toBe('把 4 个提交的 Fix the login 合并到无。');
});

it('brings what the page needs, and only that', () => {
  const head = (source: string) => /<script setup[^>]*>([^\n<]*)/.exec(rewritten(source).code)?.[1];
  expect(head(inPage('<p>Text</p>'))).toBe("import { inLanguage } from '../i18n';");
  expect(head(inPage('<p>{{ n }}</p>'))).toBe('');
  expect(head('<template><p>Text</p></template>')).toBe("import { inLanguage } from '../i18n';");
  expect(head(inPage("<p>{{ t('Text') }}</p>"))).toBe("import { t } from '../i18n';");
  expect(head(inPage("<p>{{ on ? tn(n, '{0} task', '{0} tasks') : t('None') }}</p>", "import { t } from '../i18n';")), 'what the script has already is not brought twice').toBe("import { tn } from '../i18n';import { t } from '../i18n';");
});

it('knows the line of each text, and which page it is from', () => {
  const source = '<script setup lang="ts">\nconst n = 1;\n</script>\n\n<template>\n  <p>\n    First {{ n }}\n  </p>\n  <p>Second</p>\n</template>\n';
  const { messages: found, map } = rewritten(source);
  expect(found.map((m) => [m.text, m.line])).toEqual([['First {0}', 6], ['Second', 9]]);
  expect(map.sources).toEqual(['/src/board/Page.vue']);
});

it('reads a page as the same messages again after it was rewritten', () => {
  const once = rewritten(inPage('<p title="A title">Press <kbd>K</kbd> or {{ n }}</p>'));
  expect(messages('<p title="A title">Press <kbd>K</kbd> or {{ n }}</p>')).toEqual(['A title', 'Press {0} or {1}']);
  expect(rewritten(once.code).messages).toEqual([]);
});
