// Opens the screens in another language of the console: UI_LANG=zh. The scenes, and the checks of
// the Chinese start page, find a control by its English name. Here such a name also finds the
// text that a table of the languages has for it. A text that is not translated yet keeps its
// English name, so both are looked for.
import { readFileSync } from 'node:fs';

export const LANGUAGE = process.env.UI_LANG ?? 'en';

/** The texts of all languages, each beside its English. A page has those of one, and the names in the others are not on it. */
const table = JSON.parse(readFileSync(new URL('./names.json', import.meta.url), 'utf8')); // written by playwright.sh

const escaped = (text) => text.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');
const PLACE = /\{(\d+)\}/;
/** A Chinese text has a space beside a value that is not Chinese, and only there (src/i18n/index.ts). */
const spaced = (text) => text.replace(/(?<=\p{Script=Han}) (?=\p{Script=Han})/gu, '').replace(/(?<=\p{Script=Han})(?=[A-Za-z0-9])|(?<=[A-Za-z0-9])(?=\p{Script=Han})/gu, ' ');
/** Each English text, without its meaning, with what stands for it. */
const entries = table.filter(([key, text]) => text && /\p{L}/u.test(key)).map(([key, text]) => {
  const [english, order] = [key.split('|')[0], []];
  const form = english.split(PLACE).map((part, i) => (i % 2 ? (order.push(part), '(.+?)') : escaped(part))).join('');
  return { english, text, order, whole: new RegExp(`^${form}$`) };
});

/** The texts that can stand for an English one, as `how` makes them of a text and the values at its places. */
function told(name, how) {
  return entries.flatMap(({ text, order, whole }) => {
    const values = whole.exec(name)?.slice(1);
    // A place at both ends of nothing, such as "{0}, {1}", would take any text.
    if (!values || values.join('').length === name.length) return [];
    return [how(text, (place) => values[order.indexOf(place)], (place) => order.indexOf(place) === order.length - 1)];
  });
}
const translated = (name) => told(name, (text, value) => spaced(text.replace(new RegExp(PLACE, 'g'), (_, place) => value(place))));

/** What a scene looks for, in English or in the language. */
function either(name, exact) {
  if (typeof name === 'string') {
    // Without "exact", some words of a sentence are enough, as for Playwright. One word is in too many.
    // Of a text with places, it is the part between two of them that has the words.
    const within = !exact && name.includes(' ') ? entries.filter(({ english }) => english !== name && english.includes(name)).flatMap(({ english, text }) => {
      const at = english.split(PLACE).findIndex((part, i) => i % 2 === 0 && part.includes(name));
      return text.split(PLACE)[at]?.trim() || [];
    }) : [];
    const others = [...translated(name), ...within];
    if (!others.length) return name;
    const all = [name, ...others].map(escaped).join('|');
    return exact ? new RegExp(`^\\s*(?:${all})\\s*$`) : new RegExp(all, 'i');
  }
  if (!(name instanceof RegExp)) return name;
  // Of a pattern it is not known what it leaves open, so each text that it fits stands for itself.
  // One that is only places, such as “{0} {1}”, would fit everything.
  const others = entries.filter(({ english, text }) => english.length > 2 && /\p{L}/u.test(text.replace(/\{\d+\}/g, '')) && name.test(english.replace(/\{\d+\}/g, '1')));
  const [begins, place] = [name.source.startsWith('^') ? '^\\s*' : '', name.source.includes('\\d+') ? ' ?\\d+ ?' : ' ?.+ ?'];
  const forms = others.map(({ text }) => `${begins}${text.split(PLACE).map((part, i) => (i % 2 ? place : escaped(part.trim()))).join('')}`);
  // One without anything open, such as /^Checks of Export/, can have the first words of the value of a text in it.
  const plain = name.source.replace(/^\^|\$$/g, '').replace(/\\(.)/g, '$1');
  if (!/[*+?()|[\]]/.test(plain)) {
    forms.push(...told(plain, (text, value, isLast) => `${begins}${text.split(PLACE).map((part, i) => (i % 2 ? ` ?${escaped(value(part))}${isLast(part) ? '.*' : ''} ?` : escaped(part.trim()))).join('')}`));
  }
  return forms.length ? new RegExp([name.source, ...forms].join('|'), name.flags) : name;
}

/** [aria-label="Close"] in a selector is also that of the other language. */
const ATTRIBUTE = /\[(aria-label|title|placeholder)([\^*]?)="([^"]+)"\]/g;
function selector(css) {
  if (typeof css !== 'string') return css;
  return css.replace(ATTRIBUTE, (all, name, how, value) => {
    const others = how ? entries.filter(({ english }) => (how === '^' ? english.startsWith(value) : english.includes(value))).map(({ text }) => text.split(PLACE)[0]).filter(Boolean) : translated(value);
    return others.length ? `:is(${[all, ...others.map((o) => `[${name}${how}="${o}"]`)].join(', ')})` : all;
  });
}

const patched = new WeakSet();
/** Has everything that is looked for on a page found by its name in the language. */
export function inTheLanguage(page) {
  for (const { prototype } of [page.constructor, page.locator('body').constructor, page.frameLocator('iframe').constructor]) {
    if (patched.has(prototype)) continue;
    patched.add(prototype);
    const replace = (method, change) => {
      const own = prototype[method];
      if (own) prototype[method] = function (...given) { return own.apply(this, change(...given)); };
    };
    for (const by of ['getByText', 'getByLabel', 'getByPlaceholder', 'getByTitle']) replace(by, (name, options) => [either(name, options?.exact), options]);
    replace('getByRole', (role, options) => [role, options && 'name' in options ? { ...options, name: either(options.name, options.exact) } : options]);
    const having = (options) => (options?.hasText ? { ...options, hasText: either(options.hasText) } : options);
    replace('locator', (css, options) => [selector(css), having(options)]);
    replace('filter', (options) => [having(options)]);
  }
}
