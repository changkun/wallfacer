---
title: Tokens and Primitives
status: complete
depends_on: []
affects:
  - frontend/src/styles/
  - frontend/src/stores/prefs.ts
  - frontend/index.html
  - frontend/tests/designSystem.test.ts
effort: large
created: 2026-09-05
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# Tokens and Primitives

## Overview

The values and the shared classes that every screen is made of. A component
writes no color, radius or size of type of its own; it takes them from here.

## Colors

`styles/tokens.css` holds the default palette, Graphite, in light and dark.
`styles/palettes.css` holds the others: Midnight and Wine. A palette sets surfaces, ink, rules
and the accent, and nothing else. The colors of states and of names are the same in all of
them, so that a color means the same whatever a person has chosen, and all else is derived.

**How a color is chosen.** Three sets were made and taken back: pages with a pastel tint and a
pale teal looked cheap, a beige page beside a deep green is how several other products look, and
a window that went from blue through violet to red was decoration that had to be explained.
What holds since then:

1. Greys without a tint are the default. The ground is quiet, and color belongs to what the
   person works with: a state, a name, a picture, the logo of a company.
2. A color of the window is a choice, and is one flat, deep color in one place, the ground of
   the window with the rail on it. A page is a plain grey, never a pastel. There are no gradients.
3. What must not be overlooked, such as a task that waits, is `--gold` with dark words on it,
   at most once on a screen. The button that syncs a branch is `--exchange`, a dark red orange. It is never a pale wash of a state.
4. There is no orange close to that of Claude, no violet blue as our accent, and no teal.
5. A color for a glyph is clear and bright, and the same color as text is darker (`-ink`).
   One value for both comes out muddy.
6. It is looked at on a real page, in light and in dark, beside others, before it is used.

In both themes what is nearer to the person is lighter: a side list, the page, a card. In light
the window and the columns of a board share one pale grey, and the page is close to white. Every
palette keeps steps, so that the grounds alone tell the parts apart, without a line: at least
3.4 of lightness (L* of CIELAB, 0 to 100) from a grey rail and from a column to the page, and
from the page to a card 2 in light and 5 in dark. The design-system test holds them. A rail with a color of its
own is told apart by that; it wears the dark theme in light as well (`darkGround` in
`stores/prefs.ts`).

**Controls have no color of their own.** A button, a switch, a checkbox, a chosen
tab and a tick are ink and grey, and in Graphite the accent is ink too. The one exception is the button
that merges or opens a pull request, which is green (`.btn.merges`). That leaves
color for what the system reports, for names and for the accent, which is for links, the
focus and what is new. A choice that a browser still has stored from an
earlier set gives Graphite.

The values are in the stylesheet.

| Token | For |
|---|---|
| `--ground-top`, `--bg-deep`, `--ground-foot` | the window, with the rail on it, from top to bottom |
| `--bg` | the page |
| `--bg-sunk` | side lists, which lie beside the page, and the columns of the board |
| `--tint-neutral` | wells: code, a quote, the head of a table, the output of a command |
| `--bg-card` | cards, fields, menus, dialogs |
| `--bg-hover`, `--bg-active` | the row under the pointer, and the one that is open; the second is also the track of a choice side by side |
| `--bg-chosen` | the chosen one of a few side by side, over its track |
| `--ink` | text |
| `--ink-2` | text of second rank |
| `--ink-3` | labels, notes, placeholders |
| `--ink-off` | the words of what cannot be pressed, or its fill where it is ink; derived from the ink and the page |
| `--ink-4` | marks and lines, never text to be read |
| `--rule`, `--rule-2` | hairlines; the edge of a control |
| `--accent` | links, the focus, what is new |
| `--ok` | done, passed |
| `--warn` | waits for a person |
| `--run` | at work |
| `--err` | failed |
| `--purple` | plans, merged |
| `--gold`, `--gold-fg` | the one mark that must not be overlooked |
| `--exchange`, `--exchange-fg` | the button that syncs a branch with its remote |
| `--merge`, `--merge-fg` | the button that merges or opens a pull request |
| `--write-below` | the room below a field at the foot of a page or a panel, so that two beside each other end at one height |

Each of the six colors $c$ has two derived forms:

$$
\text{wash} = \operatorname{mix}(c, \text{transparent}, w), \qquad
c\text{-ink} = \operatorname{mix}(c, \text{ink}, s)
$$

The lighter the color, the less of it is in its text: $s$ is 50 % for `--warn` and 74 % for
`--run`. They are derived again wherever `data-theme` is set, so also in the rail. The plain color is for areas, dots and borders. Text takes the form `-ink`, also
on a wash of the same color.

What people name has a color by its name: a workspace in the letter beside it, a
tag in a short bar before it. `hueOf(name)` (`lib/hue.ts`) picks one of
`--hue-1` to `--hue-6` from the letters, so the color is the same on every screen
and stored nowhere. The six are blue, pine, olive, brown, pink and plum. None is
amber or red, because those ask for attention. The mark of a tag is a bar because
a round dot on a card is a state.

A **well** lies on a card, on the page and in a message, so it has no color of its own but a
tint of the ink: lighter than what is below it in the dark, darker in light. One dark grey for
all of them made black patches on a card and could not be seen on the page.

The **chosen one of a few** is lighter than its track in both themes, by at least 5 of L*.

**What cannot be pressed** keeps its look and is paler: the ink button is `--ink-off` with the
words of the page on it, a hairline becomes `--rule`, and words are in `--ink-off`. It never gets a
grey fill, which would be a third look and is seen first where it says least. `--ink-off` is as pale
as words can be that are still read, 4.5 to 1 on every surface of the page, and is seen to be paler
beside `--ink-2` in both themes. A button that would destroy something is not red then, and a
picture without words has `--ink-4`. The rules are in `styles/primitives.css` alone.

Two limits hold for every palette, in light and dark. Every ink meant for text has
a contrast of at least 4.5 to 1 on all five surfaces, also under the fill of an
open row, and so has every `-ink` form on the surfaces and the washes. Body text
has at least 10 to 1 on the page:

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

| Token | Computer | Phone | For |
|---|---|---|---|
| `--fs-xs` | 12px | 13px | a key, a count, and the code of a diff, a step or a problem, which stands among other text |
| `--fs-sm` | 13px | 14px | what stands beside or below a line, and the code of a file, a document or a log |
| `--fs-base` | 14px | 16px | all other text: names, controls, fields, messages, the heading of a group |
| `--fs-lg` | 16px | 17px | the title of a dialog, the name in the bar of a phone, and the text of a file that is read in full |
| `--fs-xl` | 18px | 20px | the name of an open task, the first heading of a text, and the title of a page with one thing to do |
| `--fs-2xl` | 24px | 28px | the title of a page |

A component writes no size of its own, and no part of another size: an em in an em is a size that nobody
has chosen. A text has its headings from the same scale, 18, 16 and 14px in a message and while it is
written, 24, 18 and 16px as a file. Code within a line is one step below the text around it (`--code`),
because the letters of the monospace font are larger.

The interface is set in Inter: headings of groups, names, states, counts, tags,
paths, branches and keys, all in sentence case and with figures of equal width
where numbers stand in a column. The monospace font of the system is for what is
run, edited or compared: commands, output, files, diffs, and a name inside a
sentence that is typed exactly as it stands.

## Shape

| | Values |
|---|---|
| Radius | `--r-xs` 4px inside a control and for the marks of a state, `--r-sm` 6px for controls and rows, `--r-md` 8px for what is as high as a line, `--r-lg` 10px for cards and menus, `--r-xl` 12px for the page and its columns, `--r-float` 16px for the field to write in and for what floats and has one in it: dialogs and the chat |
| Height | `--h-control` 28px for fields, lists to choose from and tabs, 44px on a phone; `--h-button` 28px for buttons, 38px there; `--h-control-sm` 24px for small buttons and lists, 34px there, where `.seg` has it too; rows of the rail 28px; `--touch`, the least height of what is pressed, 44px on a phone |
| Shadow | `--sh-pop` for what floats over the page. A field has a faint one, so that it is seen where to write: `--sh-write` the box for a longer text, `--sh-field` a field of one line. A card has a hairline and no shadow |

**On a phone what is round is rounder**, because the window itself is: `--r-xs` 6px, `--r-sm` 12px,
`--r-md` a capsule, `--r-lg` 18px, `--r-xl` 22px, `--r-float` 28px. So a button and a field of one line
are capsules there, a button with an icon alone is a circle, and what holds more than a line, such as
code or a card, has `--r-lg`. A sheet has `--r-sheet`, 36px, and lies 8px inside the window, so that its
corners run parallel to those of the device. `--phone-side`, 16px, is the one distance from the edge of
the window for all that is on the page and over it.

Everything that can be pressed or typed in has the same radius and the same height,
so a button has the corners and the edges of the field beside it. What lies inside a surface takes the radius
of the surface less the padding between them, so that the two curves run
parallel. Only switches, avatars and bars that measure something are round.

What is open or chosen lies on a fill: the page in the rail, a tab, the entry of
a list, a button whose menu is shown over the page. What opens a part of the page below it is
no place where the person is: only its arrow turns. The row under the pointer has the lighter
fill, and where there is only a finger nothing has it: `scripts/hover.ts` puts every rule for
`:hover` in a query for pointers, because a finger leaves it on what it pressed last. The accent is for links, the focus and the marks on text.

## Bars and feet

`styles/cover.css` has the class of a bar that a page scrolls beneath, `.cover`: the top bar,
the head of a column of the board, the head of a chat, and the tabs over a spec and of an open
task. With `.cover--foot` it is what a page ends at: the field of a chat and of an open task.
Its ground is that of what it lies on (`--cover`, else `--bg`), and nothing shows through. On a phone
these bars have no ground: see [Glass](#glass).

- **Letters run out into the bar.** With `.cover--head` the ground goes on for 10px below the bar and
  fades, at a foot for 20px above it. A web page and a drawing have a ground of their own (`.own-ground`), which
  begins at the bar.
- **What scrolls beneath a bar** begins at the upper edge of the card and leaves room
  for the bar. `--under-bar` (`dock.css`) is that room, and `.under-bar` is for a
  page of several panes, each of which leaves it.
- **A foot is not in what scrolls.** The field of a chat and of an open task stands beside the
  pane of the messages, so it also stays where it is when a pane is drawn beyond its end.

## Glass

On a phone `styles/glass.css` draws what floats over the page. It is imported last and has all rules
of the material; no component has one.

| Is glass | Is not |
|---|---|
| The buttons of the bar and the capsule that several of them share | The page and everything on it: cards, rows, fields, tabs, code |
| The tabs and choices in the bar | A name in the bar, which is not pressed |
| The field to write in at the foot | The one main button, which is ink |
| The bar at the foot | A sheet, a window and what lies in one |
| A menu, a list to choose from, a panel, a notice | What lies on a piece of glass |

- **It lets a color through and no letter**: a blur of 20px below `--glass`, 72 % white in light and 86 %
  grey in the dark. What has many words, such as a menu, is thicker (`--glass-thick`). Grey words on it take
  `--ink-2`, so that all have 4.5 to 1 over any ground.
- **What scrolls beneath fades at the edge of the window.** A bar has no ground of its own. The page
  runs out into its color there and is blurred a little, so that a line under a button is not taken
  for one to read. Between two pieces the page is pressed.
- **Buttons that belong together share a piece**, such as a filter and **…**. A choice, a list and a button with a
  word have one each.
- **Who asks for less has none.** With less transparency or more contrast in the settings of the device, and
  in a browser that has no blur, the same pieces have the ground of a card. The words have their contrast on the glass as well.

A **choice of a few** (`.tabs`, `.seg`) is a track with the open one on a lighter piece. Where the track
floats it is glass, and the open one a tint.

## A list at the side

The specs, the files, the chats and the settings have a list at the left of the page. Its hairline
goes from the top of the window to its foot, and the ground of the bar begins beside it. Below the bar
the line made a corner with it, and the bar cut the list from the name that stands over it.

- The element of the list has the class `.side-list` (`styles/side-list.css`), which draws the line
  and leaves room for the bar.
- It has the directive `v-side-list` (`ui/sideList.ts`) as well, which tells the bar where the list
  ends (`--side`), also while the edge is dragged.
- While the list has the page alone, as on a phone, the directive is false and the class is not
  there: no line, and the bar lies over the list.
- No list draws a line of its own at its right, and none adds room for the bar.

## Movement

`styles/motion.css` has every movement, and `ui/motion.ts` those that depend on
where a thing was a moment ago. A component names one of them and has none of its
own.

| What happens | How it is shown | Time |
|---|---|---|
| The pointer is on a control, or a switch is turned | its color or its thumb changes | `--dur-hover` 0.16s |
| A button is pressed | it gives way a little | `--dur-hover` |
| A dialog, a notice, a sent message or an opened part appears | it rises by 7px (`rise`), the ground behind a dialog fades in (`fade`) | `--dur-in` 0.18s |
| A menu or a list opens | it unfolds from the corner at its button (`unfold`, set by `ui/place.ts`) | `--dur-in` |
| A dialog or the search is closed | it fades where it was (`v-fade`) | 0.12s |
| A card of the board, a chat or a notice changes its place | it glides there, over the columns if it goes to another one; what is new rises, what is gone fades (`useGlide`) | 0.28s |
| Another tab, page or choice is chosen | the fill slides from the old one to the new one (`v-marker`) | 0.28s |
| The first message is sent | the field goes from the middle of the chat to its foot (`useGlide`) | 0.28s |
| Work is going on | a turning circle, or a dot that breathes | until it is done |

- The page is at its end at once, and the movement is laid over it. A press during
  a movement reaches the right place, and nothing has to wait for a movement to
  end.
- What leaves is put back for its last movement. It is `inert`, so neither a
  press nor the keyboard reaches it.
- `useGlide` measures when the order of a list changes and at no other time. It
  moves only what can be seen, and nothing if more than twelve things come or go,
  because then it is another list. A card that was dragged is not moved again.
- A page is shown without a movement: it is large, and a person changes pages
  often. The fill in the rail says where they went.
- `base.css` stops the movements of the styles where the system asks for less
  motion, and `ui/motion.ts` asks before each of its own.

## Classes

`styles/primitives.css` has the shared classes.

| Class | What it is |
|---|---|
| `.btn` | the ink button, which starts the work of a screen: one for each screen or dialog |
| `.btn.ghost` | with a hairline: the other ways to go on, at the foot of a dialog or the head of a page |
| `.btn.quiet` | words without a frame, for every control inside the content; `.lead` has the hairline and is the next step among several, `.block` is a line of a list that begins something new, `.at-edge` puts its words on the left edge of the text around it and `.at-end` on the right one, as for an `.icon-btn` |
| `.merges` | the button that merges or opens a pull request, in green, whatever its rank |
| `.danger`, `.dashed`, `.sm`, `.lg`, `.block` | what a button destroys, its size, its state |
| `.icon-btn` | a button with an icon only, without a border; `.solid` is the ink one |
| `.prompt-box`, `.prompt-box__bar` | the box in which a person writes Markdown, drawn by `ui/markdown/MarkdownField.vue`: the tools, the text, and below it in the same frame what concerns it |
| `.state` with `-ok`, `-warn`, `-run`, `-err`, `-merged`, and `.pulse` | a state in a word or two behind a dot, which has the color |
| `.list-rows`, `.list-row`, `.list-row__name`, `.list-row__beside`, `.list-row__end`, `.list-none` | a list on the page or in a menu, without a frame: rows of one height, a mark, the name, what is known of it in grey right behind, and what ends every row |
| `.list-cards` | a list whose items need more than a line: each is a `ui/ListCard.vue`, with where it is, a mark, the name, why it is there and its buttons |
| `.menu-rows`, `.menu-rows__name` | a group of such rows in a menu, and its name |
| `.group`, `.group-head`, `.group-foot` | a heading in ink and its rows on the page itself, for the pages of settings, agents and numbers |
| `.words-only` | a list to choose from that is words and an arrow; at the end of a row its arrow ends where a switch does |
| `.card`, `.card-foot` | a surface of its own, and a foot that is as high as a row |
| `.rows`, `.row`, `.row-main`, `.row-title`, `.row-meta`, `.row-help`, `.row-end` | a list in a group or a card |
| `.field`, `.field-wrap` | a field to type in |
| `.seg`, `.seg-btn` | a choice of few, side by side, drawn by `ui/AppSegments.vue` |
| `.tabs`, `.tab` | tabs, drawn by `ui/PageTabs.vue`. Their words begin where the text below them does, so the ground of the first one reaches out to the left |
| `.eyebrow`, `.link`, `.muted`, `.count` | text with a role |

**What is seen is lower than what a finger presses.** On a phone a small button (`.sm`, `.quiet`) and a segment
are drawn 34px high, every other button 38px, and all are
pressed 44px high: their `::after` reaches over the upper and the lower edge, as `.reach` does. Beside another control it ends
in the middle of the room between the two (`--between`, which is the gap of the line). A box that cuts
off what stands out of it, such as a line of tabs that scrolls, is itself `--touch` high. What floats
over the page of a phone, and the one step at its foot, is drawn as high as it is pressed.

**A button is wider than it is high.** There is more room beside its words than above them, in every
size and on every device; a button that is only made higher for a finger becomes a block. `inspect.mjs`
measures this on every screen, and that the words are in the middle of the button and a small
picture on the middle of the words beside it.

**Steps below each other have one width**, that of the longest of their words. `--w-step` is this
width, for each language and size of window; `.even-steps` on a page and `.list-cards` hand it to
their steps as `--step`, and a card of the board, which is narrow, and the settings, whose steps
have longer words, take a part of it or more. A step that stands alone is as wide as its words.

**The ground of a row keeps clear of what is around it**: 2px from the ground of the next row, 4px
from a frame below it, and 4px from the edge of a round box, or as far from all sides of it.
`inspect.mjs` measures these as well.

**What stands in a round corner is as far from its side as from its top.** The first words of a
field with buttons below them (`field-shape.css`) keep to this, and so do the buttons at the top of
a phone: `--top-room` is the room above its bar, at least as much as this needs, and what the system
takes for the clock.

A row in a card is 40px high for a pointer and at most 46px for a finger, with its line and a
control of 44px in it. Nothing is added for the control.

**A group has no frame.** Its rows are `--h-control` high with 4px between them, and no line divides
them. The heading, the names and the fields begin on the left edge of the page and every value ends
on the right one; the ground under a pointer reaches 14px beyond both. What stands beside the name of
a setting has its size and is paler, and only a sentence below it is smaller. In a list of tasks, chats,
notes or files, what is known of each is smaller beside the name as well. A list to choose from is words with
an arrow, and only what a person writes in has a ground. The words of a button that ends a row end at
the same edge as every other control. In a group of the settings (`ui/SettingsCard.vue`) `.row-field`
is a word with a field beside it at any width, and `.row-stacks` puts what is beside its text below
it where the group is narrow.

**On a phone a group lies on one piece** (`--bg-group`, `--r-xl`), with a line between two rows that begins
where their names do. Its heading and the sentence below it are on the edge of the names. A field in it is a
capsule inside the row, a switch is as large as a finger, and there is no ground under a pointer. A
row is as wide as the window there, and without the piece nothing would say which value belongs to
which group.

The page is one column in the middle (`ui/PageFrame.vue`): 720px for settings (`column`), 804px for
text and lists (`reading`).

What needs behavior is a component in `ui/` and not a class: dialogs, menus,
lists to choose from, switches.

## Tests

`tests/designSystem.test.ts` reads the files. It computes the contrasts of every
palette, and refuses a size of type that is no token, a color, a weight or a radius that is
written in a component and has a token, a state that changes the weight, a blur outside `glass.css` or for a wide window, a movement or a time for one outside `motion.css` and the tokens, a small button with a frame,
a palette that sets a derived value, and the monospace font, the strong weight or
a round shape where this page does not name it. `stores/prefs.test.ts` holds the list
of palettes in step with the script in `index.html` that sets the palette before
the first paint. For glass it has the list of what may be made of it, and computes the contrast of
its words over white, over black and over the ink of a button.

What the browser makes of the sizes is measured: `scripts/ui-shots/inspect.mjs` takes the size and the
weight of every visible text and of what a field shows, on every screen in every window, and names each
that is not in the scale for this width, which it reads from the page. What has a type of its own is in
`scripts/ui-shots/ownType.mjs`, each with its reason: the grid of a terminal, the whiteboard, and the letter in a mark. A page inside the
page, such as a preview, is not measured.

## Decisions

- Radii and shadows belong to the system and not to a palette. A palette is a
  matter of taste, and the shape of a button is not.
- There are two looks for a button, ink and a hairline, and words without either. A grey fill
  was a third: beside a white button and a black one it read as a button that cannot be
  pressed, and on a phone as a block. Words are for what stands in every row and on every
  card, because a page of frames reads as a form to fill in.
- Buttons are capsules on a phone and nowhere else. On a computer a capsule stands beside fields and
  cards with small corners, looks like a part of another product, and rows of them are restless. On a
  phone the fields are capsules too, and what is around the page, the system and its keyboard, is as round.
- Rank is a matter of grey and not of weight. A board shows some twenty names at
  once, and in bold they would all call at the same time.
- A fill marks what is open. A white sheet with a shadow, a line below a tab and a
  wash of the accent say the same in three ways, and each needs attention of its
  own.
- Body text is 14px, one step below the reading pages of other products, because
  four columns of tasks stand side by side.
- The code of a diff is smaller than that of a file. It stands between two columns of numbers, often
  beside a second pane, and a line that wraps is harder to compare than small letters are to read.
