# Languages

The console speaks English and Chinese. The English text in the source is the key of its translation, and a test names every text that a language lacks. The design and the table of terms are in `specs/shared/languages.md`.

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
- **Take dates, durations and numbers from `lib/format.ts`.** They follow the language. `plural()` is English only and is for folders that are not translated yet.
- **A sentence of the server** is looked up with `fromServer()`, and `api/client.ts` does it for each refusal.
- A new part with a property that a person reads, such as `help`, has its name in `scripts/i18n/texts.ts`. `title`, `label`, `placeholder` and the like are known.
- `translate="no"` on an element leaves what is in it alone. `code`, `pre` and `kbd` need no such word.

## Adding the Chinese

Run it in `frontend/`:

```bash
bun run texts            # how much each folder still lacks
bun run texts zh board   # what src/board/ lacks, as lines to copy
```

The lines stand under the name of the table that they belong to: `src/i18n/zh/board.ts`, or `shared.ts` for a text of several folders. A new table also goes into `src/i18n/zh/index.ts`. A sentence of the server goes into `answers.ts`, word for word as it is in `internal/`.

Then `bunx vitest run tests/languages.test.ts` says what is missing, left over or in the wrong place.

## Finishing a Folder

`FINISHED` in `frontend/tests/languages.test.ts` names the folders that are held to all of this.

1. Put each text that `bun run texts zh board` lists as not in `t()` into `t()` or `tn()`. A text that no person reads goes into `scripts/i18n/plain.txt`, a name that every language keeps into `names.txt`.
2. Look at sentences that are put together with `+`, `.join()` or a template string, and write them whole.
3. Fill in the table, and add `'board/'` to `FINISHED`.
4. Run `bun run typecheck` and `bun run test`. English has to stay as it is, so a test of a page changes only where it reads a source file.
5. Look at its screens in Chinese, wide and on a phone:

```bash
UI_LANG=zh frontend/scripts/ui-shots/ui-test.sh --only board,board-empty --shots ./out
UI_LANG=zh frontend/scripts/ui-shots/demo.sh node snap.mjs --only board --theme both --out ./out
```

The scenes find a control by its English name, in Chinese too.

## Adding a Language

1. Add it to `LANGUAGES` in `src/i18n/index.ts`, with its own name, its tag and the one for dates.
2. Make `src/i18n/<name>/` with the same tables. `bun run texts <name>` lists what is missing.
3. Add what the language does not use to `NOT_SAID` in the test, and its terms to the spec.
4. Give `lib/format.ts` a test as in `format.zh.test.ts`, and look at the screens: longer words need more room than English ones.
