// The review of a pull request while it is being written: a text, comments on lines, and what
// it decides. What agents found becomes a part of it once; from then on it is the person's.
import { defineStore } from 'pinia';
import { api } from '../../api/client';
import type { Full } from '../../api/types';
import type { NewPullReview, PullReading, PullToReview, ReviewFinding, ReviewVerdict } from '../../api/types.gen';
import { keptDrafts } from '../../lib/drafts';
import { inWorkspace } from '../../stores/openWorkspace';
import { commentOn, type DiffFile, type LineComment } from '../../task/open/diff';

export interface PullPlace { folder: string; number: number }
export type Pull = Full<PullToReview>;
export type Reading = Full<PullReading>;

interface ReviewComment extends LineComment {
  /** Agents wrote it, and nobody has changed it. */
  found?: true;
}

interface ReviewDraft {
  verdict: ReviewVerdict;
  text: string;
  comments: ReviewComment[];
  /** When the agents were done whose findings are in here, and what they put into the text. */
  taken: string;
  foundText: string;
}

const EMPTY: ReviewDraft = { verdict: 'comment', text: '', comments: [], taken: '', foundText: '' };

export const idOf = ({ folder, number }: PullPlace) => `${folder}\n${number}`;
const saysOf = (f: ReviewFinding) => `${f.title}\n\n${f.text}`;
const nameOf = (path: string, line: number) => `\`${path}${line ? `:${line}` : ''}\``;
const joined = (...parts: string[]) => parts.map((p) => p.trim()).filter(Boolean).join('\n\n');

/** Where a line of a file stands in the changes, as they are after them. */
function shownAt(files: readonly DiffFile[], path: string, number: number) {
  const file = files.find((f) => f.path === path);
  const line = number ? file?.lines.find((l) => l.newLine === number) : undefined;
  return file && line && { file, line };
}

/** Whether the line of a comment is still what it was when the comment was written. */
export function isShown(files: readonly DiffFile[], c: LineComment): boolean {
  return !!files.find((f) => f.path === c.path)?.lines.some((l) => (c.removed ? l.kind === 'del' && l.oldLine === c.line : l.newLine === c.line) && l.text === c.code);
}

/** What is posted. GitHub takes comments only on lines that it shows, so the others are named in the text. */
export function reviewOf(place: PullPlace, pull: Pull, files: readonly DiffFile[], draft: Pick<ReviewDraft, 'verdict' | 'text' | 'comments'>): NewPullReview {
  const written = draft.comments.filter((c) => c.text.trim());
  const [here, elsewhere] = [true, false].map((shown) => written.filter((c) => isShown(files, c) === shown));
  return {
    folder: place.folder, number: place.number, head: pull.head, verdict: draft.verdict,
    text: joined(draft.text, ...elsewhere.map((c) => `${nameOf(c.path, c.line)}: ${c.text.trim()}`)),
    comments: here.map((c) => ({ path: c.path, line: c.line, removed: c.removed, text: c.text.trim() })),
  };
}

export const useReviewStore = defineStore('pull-reviews', () => {
  const { of, keep } = keptDrafts<ReviewDraft>('wallfacer-pull-reviews', EMPTY, (d) => !d.text.trim() && !d.comments.length && !d.taken);

  const write = (id: string, change: Partial<Pick<ReviewDraft, 'text' | 'verdict'>>) => keep(id, change);
  const comment = (id: string, written: ReviewComment) => keep(id, { comments: [...of(id).comments.filter((c) => c.at !== written.at), written] });
  const remove = (id: string, at: string) => keep(id, { comments: of(id).comments.filter((c) => c.at !== at) });

  /** Puts what agents found into the review, in place of what they found before and nobody changed. */
  function take(id: string, reading: Reading, pull: Pull, files: readonly DiffFile[]) {
    const draft = of(id);
    if (reading.state !== 'done' || draft.taken === reading.since) return;
    const comments = new Map(draft.comments.filter((c) => !c.found).map((c) => [c.at, c]));
    const beside: string[] = [];
    for (const finding of reading.findings) {
      // The lines of another commit can have other numbers.
      const shown = reading.head === pull.head && shownAt(files, finding.path, finding.line);
      if (!shown) {
        beside.push(`${nameOf(finding.path, finding.line)}: ${saysOf(finding)}`);
        continue;
      }
      const found: ReviewComment = { ...commentOn(shown.file, shown.line, saysOf(finding)), found: true };
      const there = comments.get(found.at);
      comments.set(found.at, there ? { ...there, text: joined(there.text, found.text) } : found);
    }
    const foundText = joined(...beside);
    const own = draft.foundText && draft.text.endsWith(draft.foundText) ? draft.text.slice(0, -draft.foundText.length) : draft.text;
    keep(id, { comments: [...comments.values()], text: joined(own, foundText), taken: reading.since, foundText });
  }

  async function post(place: PullPlace, pull: Pull, files: readonly DiffFile[]) {
    await api('POST', inWorkspace('/shipping/review'), reviewOf(place, pull, files, of(idOf(place))));
    keep(idOf(place), EMPTY);
  }

  return { of, write, comment, remove, take, post };
});
