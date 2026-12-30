import { h, render } from 'vue';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const KEY = 'wallfacer-language';
/** The language is fixed once for a page, so each test has a page of its own. */
const load = async () => { vi.resetModules(); return import('.'); };
const speaks = (...languages: string[]) => vi.stubGlobal('navigator', { languages, language: languages[0] });

beforeEach(() => {
  localStorage.clear();
  const answers = {
    'It failed.': '失败。', 'The command {0} was not found.': '找不到命令 {0}。', 'The spec is {0} and can become {1}.': '设计文档是{0}，可以变为{1}。', 'Pushed {0} to {1}.': '已把 {0} 推送到 {1}。',
    'complete|value': '已完成', 'drafted|value': '已起草', 'outdated|value': '已过时', ' or |value': '或', ', |value': '、', '{0} commits|value': '{0} 个提交',
  };
  vi.doMock('./zh', () => ({ answers, zh: { ...answers, Inbox: '收件箱', Open: '打开', 'Open|state': '进行中', '{0} of {1}': '{1} 之 {0}', '{0} tasks': '{0} 个任务', 'Press {0} to search.': '按 {0} 搜索。', ' |between': '', 'Move to {0} now': '现在移到 {0} 中', '{0} ago': '{0}前', '{0}, {1}': '{0}、{1}', ' |between sentences': '' } }));
});
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

it.each([
  [['zh-CN'], 'zh'], [['zh-Hans-SG'], 'zh'], [['zh'], 'zh'], [['zh-TW', 'en'], 'zh'], [['zh-HK'], 'zh'],
  [['en-GB', 'zh-CN'], 'en'], [['sv', 'zh-CN', 'en'], 'zh'], [['sv', 'ja'], 'en'], [[], 'en'],
])('takes the first language of the browser %j that it has: %s', async (languages, chosen) => {
  speaks(...languages);
  const i18n = await load();
  await i18n.speak();
  expect(i18n.language).toBe(chosen);
  expect(document.documentElement.lang).toBe(chosen === 'zh' ? 'zh-Hans' : 'en');
});

it('takes what the person has chosen before what the browser says, and nothing that it does not know', async () => {
  speaks('zh-CN');
  localStorage.setItem(KEY, 'en');
  let i18n = await load();
  await i18n.speak();
  expect([i18n.language, i18n.chosenLanguage()]).toEqual(['en', 'en']);
  localStorage.setItem(KEY, 'constructor');
  i18n = await load();
  await i18n.speak();
  expect([i18n.language, i18n.chosenLanguage()]).toEqual(['zh', undefined]);
});

it('keeps a choice, or forgets it, and loads the page again', async () => {
  const again = vi.spyOn(location, 'reload').mockImplementation(() => {});
  const { chooseLanguage } = await load();
  chooseLanguage('zh');
  expect(localStorage.getItem(KEY)).toBe('zh');
  chooseLanguage(undefined);
  expect(localStorage.getItem(KEY)).toBeNull();
  expect(again).toHaveBeenCalledTimes(2);
});

it('gives the text itself in English', async () => {
  const { t, tn, speak } = await load();
  await speak('en');
  expect(t('Inbox')).toBe('Inbox');
  expect(t('Open', { as: 'state' })).toBe('Open');
  expect(t('{0} of {1}', 3, 'ten {0}')).toBe('3 of ten {0}');
  expect(t('A {0} without a value')).toBe('A {0} without a value');
  expect([0, 1, 1200].map((n) => tn(n, '{0} task', '{0} tasks'))).toEqual(['0 tasks', '1 task', '1,200 tasks']);
});

it('gives the text of the table in another language, and English for what it does not have', async () => {
  const { t, tn, fromServer, speak } = await load();
  await speak('zh');
  expect([t('Inbox'), t('Open'), t('Open', { as: 'state' }), t('Open', { as: 'door' }), t('Not there')]).toEqual(['收件箱', '打开', '进行中', '打开', 'Not there']);
  expect(t('{0} of {1}', 3, 10)).toBe('10 之 3');
  expect(t(' ', { as: 'between' }), 'an empty translation is one').toBe('');
  expect([1, 2].map((n) => tn(n, '{0} task', '{0} tasks')), 'Chinese has one form').toEqual(['1 个任务', '2 个任务']);
  expect([fromServer('It failed.'), fromServer('Something else.'), fromServer('toString')]).toEqual(['失败。', 'Something else.', 'toString']);
});

it('knows a sentence of the server by its words, whatever values are in it', async () => {
  const { fromServer, speak } = await load();
  await speak('zh');
  expect(fromServer('The command grok was not found.')).toBe('找不到命令 grok。');
  expect(fromServer('Pushed 3 commits to main.')).toBe('已把 3 个提交推送到 main。');
  expect(fromServer('The spec is drafted and can become complete or outdated.')).toBe('设计文档是已起草，可以变为已完成或已过时。');
  expect(fromServer('Pushed complete and more to a, b.'), 'a list with a name in it stays').toBe('已把 complete and more 推送到 a, b。');
  expect(fromServer('The command a.b was not found. It failed.')).toBe('找不到命令 a.b。失败。');
  expect(fromServer('It failed. Nobody knows this one.'), 'half of it would be in two languages').toBe('It failed. Nobody knows this one.');
});

it('has a space between a Chinese word and a value that is not Chinese, and only there', async () => {
  const { t, speak } = await load();
  await speak('zh');
  const said = (...names: string[]) => names.map((name) => [t('Move to {0} now', name), t('{0} ago', name), t('{0}, {1}', name, name)]);
  expect(said('main', '主分支', '“main”', '3 天')).toEqual([
    ['现在移到 main 中', 'main 前', 'main、main'], ['现在移到主分支中', '主分支前', '主分支、主分支'], ['现在移到 “main” 中', '“main”前', '“main”、“main”'], ['现在移到 3 天中', '3 天前', '3 天、3 天'],
  ]);
  await expect(load().then(async (en) => { await en.speak('en'); return [en.t('Move to {0} now', '主分支'), en.t('{0} {1}', 'a', 'b'), en.t('({0})', '')]; })).resolves.toEqual(['Move to 主分支 now', 'a b', '()']);
});

it('puts the parts of a sentence in their places', async () => {
  const { WordsWithParts, speak } = await load();
  await speak('zh');
  const root = document.createElement('p');
  render(h(WordsWithParts, { text: 'Press {0} to search.' }, { p0: () => h('kbd', 'K') }), root);
  expect(root.textContent).toBe('按 K 搜索。');
  expect(root.children).toHaveLength(1);
});

it('refuses to begin when a text was looked up too early, because that one would stay in English', async () => {
  const { t, speak } = await load();
  t('Inbox');
  await expect(speak('zh')).rejects.toThrow('“Inbox” was looked up before the language was known');
});
