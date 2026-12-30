// Who changed the line of the cursor last, at its end. It is beside the text and no part of it:
// it takes no room in the line, and ends where the window does.
import { ChangeSet, StateEffect, StateField, type Extension, type Line, type Text } from '@codemirror/state';
import { Decoration, ViewPlugin, EditorView, WidgetType, type DecorationSet, type ViewUpdate } from '@codemirror/view';
import type { LineCommit, LineHistory } from '../api/types.gen';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { steps } from './compare';

/** What git says about a file, and the text that it says it about. */
export type History = Pick<LineHistory, 'commits' | 'lines'> & { text: string };

interface Known {
  of: History;
  before: Text;
  /** What the person has written since. */
  changes: ChangeSet;
}

const show = StateEffect.define<History | undefined>();
const known = StateField.define<Known | null>({
  create: () => null,
  update(now, tr) {
    for (const e of tr.effects) {
      if (!e.is(show)) continue;
      if (!e.value) return null;
      const before = tr.startState.toText(e.value.text);
      return { of: e.value, before, changes: changesBetween(before, tr.newDoc) };
    }
    return now && tr.docChanged ? { ...now, changes: now.changes.compose(tr.changes) } : now;
  },
});

/** Shows this history from now on. The text can have changed since it was asked for. */
export function showHistory(view: EditorView, history: History | undefined) {
  view.dispatch({ effects: show.of(history) });
}

function changesBetween(before: Text, now: Text): ChangeSet {
  if (before.eq(now)) return ChangeSet.empty(before.length);
  const changes: { from: number; to: number; insert: Text }[] = [];
  let [a, b] = [0, 0]; // as if the last line had an end too
  let run: { a: number; b: number } | null = null;
  const end = () => {
    if (!run) return;
    // What begins behind the last line begins with the end of the line before it.
    const back = run.a > before.length || run.b > now.length ? 1 : 0;
    changes.push({ from: run.a - back, to: Math.min(a, before.length), insert: now.slice(run.b - back, Math.min(b, now.length)) });
    run = null;
  };
  for (const { kind, text } of steps(before.toJSON(), now.toJSON())) {
    if (kind === 'ctx') end();
    else run ??= { a, b };
    if (kind !== 'add') a += text.length + 1;
    if (kind !== 'del') b += text.length + 1;
  }
  end();
  return ChangeSet.of(changes, before.length);
}

/** The line as it was before the changes, or nothing when it is new or was edited. An edit that was undone is none. */
function lineBefore({ before, changes }: Known, line: Line): Line | undefined {
  let at = [line.from];
  changes.iterChangedRanges((fromA, toA, fromB, toB) => {
    if (toB < line.from) at = [line.from + toA - toB];
    // It begins in what was written, and can be as far from the beginning or the end of that as it was.
    else if (fromB <= line.from) at = [fromA + line.from - fromB, toA - toB + line.from].filter((p) => fromA <= p && p <= toA);
  });
  return at.map((p) => before.lineAt(p)).find((was, i) => was.from === at[i] && was.text === line.text);
}

interface Said { words: string; title: string }

const NOT_COMMITTED: Said = { words: t('Not committed yet'), title: '' };

function saidOf({ is_you, author, at, hash, subject }: LineCommit): Said {
  const who = is_you ? t('You') : author;
  return { words: `${t('{0}, {1}', who, ago(at, Date.now()))} · ${subject}`, title: `${t('{0}, {1}', who, dateTime(at))} · ${hash.slice(0, 7)} · ${subject}` };
}

function saidAbout(now: Known | null, line: Line): Said | null {
  if (!now?.of.lines.length) return null;
  const was = lineBefore(now, line);
  if (!was) return NOT_COMMITTED;
  // Behind the last end of a line the editor has one more, which git does not count.
  const range = now.of.lines.find((r) => r.from <= was.number && was.number <= r.to);
  if (!range) return null;
  return range.commit < 0 ? NOT_COMMITTED : saidOf(now.of.commits[range.commit]);
}

class Note extends WidgetType {
  constructor(readonly said: Said) { super(); }
  override eq(other: Note) { return other.said.words === this.said.words && other.said.title === this.said.title; }
  override toDOM() {
    const el = document.createElement('span');
    el.className = 'cm-line-history';
    el.setAttribute('aria-hidden', 'true');
    el.title = this.said.title;
    el.textContent = this.said.words;
    return el;
  }
  /** A press on it is one behind the end of the line. */
  override ignoreEvent() { return false; }
}

/** What stays free at the side of the window, and with less than what there is nothing to read. */
const [EDGE, LEAST] = [12, 80];

class Notes {
  decorations: DecorationSet;
  constructor(readonly view: EditorView) { this.decorations = this.note(); }

  update(u: ViewUpdate) {
    if (u.docChanged || u.selectionSet || u.geometryChanged || u.startState.field(known) !== u.state.field(known)) this.decorations = this.note();
  }

  note(): DecorationSet {
    this.fit();
    const { state } = this.view;
    const { head } = state.selection.main;
    const said = saidAbout(state.field(known), state.doc.lineAt(head));
    // A folded line goes on to the end of what is folded.
    return said ? Decoration.set(Decoration.widget({ widget: new Note(said), side: 1 }).range(this.view.lineBlockAt(head).to)) : Decoration.none;
  }

  /** Cuts it where the window ends, so that the text cannot be scrolled further because of it. */
  fit() {
    this.view.requestMeasure({
      key: this,
      read: ({ contentDOM, scrollDOM }) => {
        const note = contentDOM.querySelector('.cm-line-history');
        return note ? scrollDOM.getBoundingClientRect().left + scrollDOM.clientWidth - note.getBoundingClientRect().left - EDGE : 0;
      },
      write: (room, { scrollDOM }) => scrollDOM.style.setProperty('--line-history-room', `${room < LEAST ? 0 : Math.floor(room)}px`),
    });
  }
}

export const lineHistory: Extension = [
  known,
  ViewPlugin.fromClass(Notes, { decorations: (notes) => notes.decorations, eventObservers: { scroll() { this.fit(); } } }),
  EditorView.theme({
    '.cm-scroller': { '--line-history-room': '0px' },
    '.cm-line-history': {
      position: 'absolute', maxWidth: 'var(--line-history-room)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'pre',
      color: 'var(--ink-3)', userSelect: 'none', cursor: 'default',
    },
    '.cm-line-history::before': { content: '"    "' },
  }),
];
