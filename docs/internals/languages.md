# Languages

The console, the guide and the changelog are in English and Chinese. The English text in the source is the key of its translation, and a test names every text that a language lacks. The design and the table of terms are in `specs/shared/languages.md`.

## Writing a Text

In a template, write plain English. The build has it looked up:

```vue
<p>Runs {{ n }} of {{ all }}</p>
<button title="New task">Add</button>
<p>Press <kbd>K</kbd> to search.</p>
```

In a script, and in an expression of a template, ask for it. A template needs no import for that:

```ts
import { t, tn } from '../i18n';

const LABELS = { open: t('Open'), done: t('Done') };
const line = t('Runs {0} of {1}', n, all);
const count = tn(tasks.length, '{0} task', '{0} tasks');
```

- **Write whole sentences.** A sentence that is put together from pieces cannot be translated: write `t('Remove {0}?', name)`, and `on ? t('It is on.') : t('It is off.')`.
- **Give `t()` the text itself**, never a variable. The tests read the source and do not run it.
- **Say which meaning**, where one English word has two: `t('Search', { as: 'place' })`.
- **Take dates, durations and numbers from `lib/format.ts`.** They follow the language.
- **A sentence of the server** is looked up with `fromServer()`, and `api/client.ts` does it for each refusal.
- A new part with a property that a person reads, such as `help`, has its name in `scripts/i18n/texts.ts`. `title`, `label`, `placeholder` and the like are known.
- `translate="no"` on an element leaves what is in it alone. `code`, `pre` and `kbd` need no such word.

## Adding the Chinese

Run it in `frontend/`:

```bash
bun run texts            # how much each folder still lacks
bun run texts zh board   # what src/board/ lacks, as lines to copy
```

The lines stand under the name of the table that they belong to: `src/i18n/zh/board.ts`, or `shared.ts` for a text of several folders. A new table also goes into `src/i18n/zh/index.ts`. A sentence of the server goes into `answers.ts`, word for word as it is in `internal/`, with `{0}`, `{1}` and so on where Go puts a value: `'The command {0} was not found.'`. A value that is a word of its own has an entry that ends with `|value`, such as `'complete|value'` or `'{0} commits|value'`. A name has none and stays as it is.

On the server, such a sentence is one string with its values, written with `fmt.Sprintf`. `sentence.All()` joins several of them. `fromServer()` finds each of them by itself, and shows the whole line in English when it does not know one. It takes each line by itself. What stands in quotation marks or between backticks is a name. What Git or another program has said comes last, after a colon, and stays as it is. A sentence with values that a page has in its own table is also named in `OF_PAGES` of `src/i18n/index.ts`. The Inbox and the notices get the sentences without Markdown and look them up with `{ as: 'plain' }`.

To read a language through, or to let somebody do it who knows it well, make a page with every text beside its translation:

```bash
bun run texts zh --page   # prints where the page is
```

It is one file that opens in a browser. A click on a translation changes it, what has none yet is marked, and **Copy changes** gives the changes as lines for the tables. They stay in that browser and change nothing here by themselves.

Then `bunx vitest run tests/languages.test.ts` says what is missing, left over or in the wrong place.

## Before a Commit

1. Look at sentences that are put together with `+`, `.join()` or a template string, and write them whole.
2. A text that no person reads goes into `scripts/i18n/plain.txt`, a name that every language keeps into `names.txt`.
3. Run `bun run typecheck` and `bun run test`.
4. Look at the screens in Chinese, wide and on a phone:

```bash
UI_LANG=zh frontend/scripts/ui-shots/ui-test.sh --only board,board-empty --shots ./out
UI_LANG=zh frontend/scripts/ui-shots/demo.sh node snap.mjs --only board --theme both --out ./out
```

The scenes find a control by its English name, in Chinese too.

## The Guide and the Changelog

`docs/guide/zh/` has a Chinese page for each page of `docs/guide/`, under the same name, and `CHANGELOG.zh.md` has the text of each version. A change of an English page and of its Chinese one belong into the same commit.

- The server sends the page of a language for `?lang=zh`, and the English one where there is no other. The website has the pages under `zh/docs/`.
- A page keeps its address in every language, and a section the name of the English one. So a link is written as in the English page, `board.md#the-filter`, whatever the heading says in Chinese. A page in `zh/` is one folder deeper, so the technical reference is at `../../internals/`.
- Names of buttons and pages are those of the console, as `src/i18n/zh/` has them.
- `docs/guide/zh/images/` has the same pictures of the console in Chinese. `regen.sh` takes both.
- The order of the pages is that of `docs/guide/usage.md`. `docs/guide/zh/usage.md` has the Chinese titles. Run `node frontend/scripts/gen-docs-index.mjs` after a change of either.
- In `CHANGELOG.zh.md` the next version is under `## 未发布`. The release does not touch this file: the website takes that text for the new version. Whoever writes the first entry after a release gives the section its heading, `## v0.9.0 - 2027-01-02`, and begins a new one.

`make site-test` compares the two: pages, sections, links, pictures, tables, lists, commands, numbers and the names of the console.

## Adding a Language

1. Add it to `LANGUAGES` in `src/i18n/index.ts`, with its own name, its tag and the one for dates.
2. Make `src/i18n/<name>/` with the same tables. `bun run texts <name>` lists what is missing, and `bun run texts <name> --page` shows it all as a page.
3. Add what the language does not use to `NOT_SAID` in the test, and its terms to the spec.
4. Give `lib/format.ts` a test as in `format.zh.test.ts`, and look at the screens: longer words need more room than English ones.
