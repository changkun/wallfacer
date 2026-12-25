---
title: Tokens and Primitives
status: complete
depends_on:
  - specs/shared/visual-identity/theme-system.md
affects:
  - frontend/src/styles/
  - frontend/src/stores/prefs.ts
  - frontend/index.html
  - frontend/tests/designSystem.test.ts
effort: large
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Tokens and Primitives

## Overview

The values and the shared classes that every screen is made of. A component
writes no color, radius or size of type of its own; it takes them from here.

## Colors

`styles/tokens.css` holds the default palette, Clay, in light and dark.
`styles/palettes.css` holds the others: Paper, Indigo, Amber, Rose and Copper. A
palette sets surfaces, ink, rules, the accent and the five states, and nothing
else. All else is derived, so a palette cannot leave the system.

| Token | Light | Dark | For |
|---|---|---|---|
| `--bg-deep` | `#f4f4f3` | `#0b0b0c` | the window, with the rail on it |
| `--bg` | `#fcfcfb` | `#131314` | the page |
| `--bg-sunk` | `#f6f6f5` | `#101011` | side lists, wells, code |
| `--bg-elevated` | `#f9f9f8` | `#18181a` | the head of a table |
| `--bg-card` | `#ffffff` | `#1b1b1d` | cards, fields, menus, dialogs |
| `--bg-hover`, `--bg-active` | 4 %, 6.5 % ink | 4.5 %, 7.5 % white | the row under the pointer, and the one that is open |
| `--ink` | `#171614` | `#eeedeb` | text |
| `--ink-2` | `#504e4a` | `#b5b3af` | text of second rank |
| `--ink-3` | `#686662` | `#979591` | labels and notes |
| `--ink-4` | `#9c9a95` | `#605e5b` | marks and placeholders, never text to be read |
| `--rule`, `--rule-2` | 7.5 %, 13 % ink | 7 %, 12 % white | hairlines; the edge of a control |
| `--accent` | `#bd5530` | `#e07a51` | what can be acted on |
| `--ok` | `#3f7a55` | `#8fb894` | done, passed |
| `--warn` | `#96631f` | `#e0bb8c` | waits for a person |
| `--run` | `#0f766e` | `#45b8ab` | at work |
| `--err` | `#a9373b` | `#db8385` | failed |
| `--purple` | `#6b4fa8` | `#b9a6e6` | plans, published |

Each of the six colors $c$ has two derived forms:

$$
\text{wash} = \operatorname{mix}(c, \text{transparent}, 14\%), \qquad
c\text{-ink} = \operatorname{mix}(c, \text{ink}, 70\%)
$$

The wash of `--warn` has 16 %, since yellow is the faintest. The plain color is for areas, dots and borders. Text takes the form `-ink`, also
on a wash of the same color.

Two limits hold for every palette, in light and dark. Every ink meant for text has
a contrast of at least 4.5 to 1 on all five surfaces, also under the fill of an
open row, and so has every `-ink` form on the surfaces and the washes. Body text
has at least 12 to 1 on the page:

$$
\frac{L_{\text{light}} + 0.05}{L_{\text{dark}} + 0.05} \ge 4.5
$$

where $L$ is the relative luminance of WCAG.

## Type

One file holds Inter in every weight (`public/fonts/inter.woff2`), and the
console uses three:

| Token | Weight | For |
|---|---|---|
| none | 400 | text, the names in a list, notes, values, counts |
| `--fw-medium` | 500 | the name of a card or a page, controls, headings inside a page |
| `--fw-strong` | 590 | the title of a page or a dialog, and headings in prose |

What ranks the rest is the grey of its ink. A state, such as open or chosen,
changes the fill or the ink and never the weight, since another weight moves the
words. Small text is set 0.8 % closer than the face comes and titles 1.4 %
(`--ls-text`, `--ls-title`); code keeps the widths of its own face.

| | Values |
|---|---|
| Size | 10, 11, 12, **13**, 14, 15, 17, 22px, by token |

The interface is set in Inter: headings of groups, names, states, counts, tags,
paths, branches and keys, all in sentence case and with figures of equal width
where numbers stand in a column. The monospace font of the system is for what is
run, edited or compared: commands, output, files, diffs, and a name inside a
sentence that is typed exactly as it stands.

## Shape

| | Values |
|---|---|
| Radius | `--r-xs` 4px inside a control and for the marks of a state, `--r-sm` 6px for controls and rows, `--r-lg` 10px for cards and menus, `--r-xl` 12px for dialogs and the page |
| Height | `--h-control` 28px for buttons, fields, lists to choose from and tabs, `--h-control-sm` 24px for the small ones, both 34px at 720px and below; rows of the rail 28px, and 40px in the drawer |
| Shadow | `--sh-pop` for what floats over the page. A card has a hairline and, in light, a shadow that is barely seen (`--sh-card`) |

Everything that can be pressed or typed in has the same radius and the same height,
so a button has the corners and the edges of the field beside it. What lies inside a surface takes the radius
of the surface less the padding between them, so that the two curves run
parallel. Only switches, avatars and bars that measure something are round.

What is open or chosen lies on a fill: the page in the rail, a tab, the entry of
a list, a button whose panel is shown. The row under the pointer has the lighter
fill. The accent is for links, switches, the focus and the marks on text.

## Classes

`styles/primitives.css` has the shared classes. Their names are those of the
other Latere products.

| Class | What it is |
|---|---|
| `.btn` with `.ghost`, `.danger`, `.dashed`, `.sm`, `.lg`, `.block`, `.pending` | a button |
| `.icon-btn` | a button with an icon only, without a border |
| `.pill` with `-neutral`, `-brand`, `-ok`, `-warn`, `-run`, `-err`, `-pub` | a state in a word or two, on a wash of its color |
| `.card`, `.card-head`, `.card-pad`, `.card-foot` | a surface with a head and a foot |
| `.rows`, `.row`, `.row-main`, `.row-title`, `.row-meta`, `.row-help`, `.row-end` | a list in a card |
| `.field`, `.field-wrap` | a field to type in |
| `.seg`, `.seg-btn` | a choice of few, side by side |
| `.tabs`, `.tab` | tabs, drawn by `ui/PageTabs.vue` |
| `.eyebrow`, `.link`, `.muted`, `.count` | text with a role |

What needs behavior is a component in `ui/` and not a class: dialogs, menus,
lists to choose from, switches.

## Tests

`tests/designSystem.test.ts` reads the files. It computes the contrasts of every
palette, and refuses a color, a weight, a radius or a size of type that is
written in a component and has a token, a state that changes the weight, a blur,
a palette that sets a derived value, and the monospace font, the strong weight or
a round shape where this page does not name it. `stores/prefs.palette.test.ts` holds the list
of palettes in step with the script in `index.html` that sets the palette before
the first paint.

## Decisions

- Radii and shadows belong to the system and not to a palette. A palette is a
  matter of taste, and the shape of a button is not.
- Buttons are not capsules. Beside a field with small corners a capsule looks
  like a part of another product, and rows of them are restless.
- Rank is a matter of grey and not of weight. A board shows some twenty names at
  once, and in bold they would all call at the same time.
- A fill marks what is open. A white sheet with a shadow, a line below a tab and a
  wash of the accent say the same in three ways, and each needs attention of its
  own.
- Body text is 13px, one step below the reading pages of other products, because
  four columns of tasks stand side by side.
