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
| `--bg-deep` | `#f0efec` | `#101012` | the window behind the rail |
| `--bg` | `#fafaf9` | `#17171a` | the page |
| `--bg-sunk` | `#f3f2ef` | `#141416` | fields, quiet buttons, wells |
| `--bg-elevated` | `#fdfdfc` | `#1c1c20` | raised rows |
| `--bg-card` | `#ffffff` | `#1f1f24` | cards, menus, dialogs |
| `--ink` | `#141311` | `#e9e8e4` | text |
| `--ink-2` | `#55524c` | `#a9a8a2` | text of second rank |
| `--ink-3` | `#686560` | `#8a8983` | labels and notes |
| `--ink-4` | `#9a978f` | `#63625d` | marks and placeholders, never text to be read |
| `--rule`, `--rule-2` | 8 %, 14 % ink | 9 %, 15 % white | hairlines |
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

Two limits hold for every palette, in light and dark. Every ink meant for text
and every `-ink` form has a contrast of at least 4.5 to 1 on all five surfaces
and on the washes, and body text has at least 12 to 1 on the page:

$$
\frac{L_{\text{light}} + 0.05}{L_{\text{dark}} + 0.05} \ge 4.5
$$

where $L$ is the relative luminance of WCAG.

## Sizes

| | Values |
|---|---|
| Type | 10, 11, **13**, 14, 15, 17, 22, 30px |
| Radius | `--r-xs` 5px inside a control and for the marks of a state, `--r-sm` 8px for controls and rows, `--r-lg` 12px for cards and menus, `--r-xl` 14px for dialogs and the page |
| Shadow | `--sh-card` for cards, `--sh-main` for the page, `--sh-pop` for what floats |

Everything that can be pressed or typed in has the same radius, so a button has
the corners of the field beside it. What lies inside a surface takes the radius
of the surface less the padding between them, so that the two curves run
parallel. Only switches, avatars and bars that measure something are round.

The interface is set in Inter: headings of groups, names, states, counts, tags,
paths, branches and keys, all in sentence case and with figures of equal width
where numbers stand in a column. The monospace font of the system is for what is
run, edited or compared: commands, output, files, diffs, and a name inside a
sentence that is typed exactly as it stands.

## Classes

`styles/primitives.css` has the shared classes. Their names are those of the
other Latere products.

| Class | What it is |
|---|---|
| `.btn` with `.ghost`, `.danger`, `.dashed`, `.sm`, `.lg`, `.block`, `.pending` | a button, 30px high |
| `.icon-btn` | a button with an icon only, 30 by 30px, without a border |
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
palette, and refuses a color or radius written in a component, a blur, a palette
that sets a derived value, and the monospace font or a round shape where this
page does not name it. `stores/prefs.palette.test.ts` holds the list
of palettes in step with the script in `index.html` that sets the palette before
the first paint.

## Decisions

- Radii and shadows belong to the system and not to a palette. A palette is a
  matter of taste, and the shape of a button is not.
- Buttons are not capsules. Beside a field with small corners a capsule looks
  like a part of another product, and rows of them are restless.
- Body text is 13px, one step below the reading pages of other products, because
  four columns of tasks stand side by side.
