// The review of a pull request while it is being written: a text, comments on lines, and
// which of the problems that agents found are a part of it. Nothing is, until the person
// keeps it.
import { defineStore } from 'pinia';
import type { PullReading, PullToReview, ReviewFinding, ReviewVerdict } from '../../api/types.gen';
import { keptDrafts } from '../../lib/drafts';
import { call, type BodyOf } from '../../stores/call';
import { commentOn, placeOf, type DiffFile, type LineComment } from '../../task/open/diff';

export interface PullPlace { folder: string; number: number }
export type Pull = PullToReview;
export type Reading = PullReading;

export interface ReviewComment extends LineComment {
  /** The problem that it was made of, as problemOf names it. A line can have several. */
  problem?: string;
  /** What the agents wrote about it. */
  wrote?: string;
}

interface ReviewDraft {
  text: string;
  comments: ReviewComment[];
  /** The problems that the person does not take over. */
  dropped: string[];
}

const EMPTY: ReviewDraft = { text: '', comments: [], dropped: [] };

export const idOf = ({ folder, number }: PullPlace) => `${folder}\n${number}`;
/** Tells a problem from the others, also when agents find it once more. */
export const problemOf = ({ path, line, title }: ReviewFinding) => `${path}\n${line}\n${title}`;
/** Tells a comment from the others of the review. */
export const nameOfComment = ({ problem, at }: ReviewComment) => problem ?? at;
const placeName = (path: string, line: number) => `${path}${line ? `:${line}` : ''}`;
const wordsOf = (f: ReviewFinding) => `${f.title}\n\n${f.text}`.trim();
const joined = (...parts: string[]) => parts.map((p) => p.trim()).filter(Boolean).join('\n\n');

/** Where a problem stands in the changes. The lines of another commit can have other numbers. */
export function lineOf(files: readonly DiffFile[], { path, line }: ReviewFinding, same: boolean) {
  const file = same ? files.find((f) => f.path === path) : undefined;
  const at = line ? file?.lines.findIndex((l) => l.newLine === line) ?? -1 : -1;
  return file && at >= 0 ? { file, at, line: file.lines[at]! } : undefined;
}

/** The comment that a problem becomes. One on a line that is not shown is named in the text. */
function commentOf(files: readonly DiffFile[], finding: ReviewFinding, same: boolean): ReviewComment {
  const [problem, wrote] = [problemOf(finding), wordsOf(finding)];
  const shown = lineOf(files, finding, same);
  const on = shown ? commentOn(shown.file, shown.line, wrote)
    : { at: `\n${problem}`, repository: '', path: finding.path, line: finding.line, removed: false, code: '', text: wrote };
  return { ...on, problem, wrote };
}

/** Whether the line of a comment is still what it was when the comment was written. */
export function isShown(files: readonly DiffFile[], c: LineComment): boolean {
  const file = files.find((f) => f.path === c.path);
  return !!file?.lines.some((l) => placeOf(file, l) === c.at);
}

/** What is posted. GitHub takes comments only on lines that it shows, so the others are named in the text. */
export function reviewOf(place: PullPlace, pull: Pull, files: readonly DiffFile[], draft: Pick<ReviewDraft, 'text' | 'comments'>, verdict: ReviewVerdict) {
  const written = draft.comments.filter((c) => c.text.trim());
  const [here, elsewhere] = [true, false].map((shown) => written.filter((c) => isShown(files, c) === shown));
  return {
    folder: place.folder, number: place.number, head: pull.head, verdict,
    text: joined(draft.text, ...elsewhere.map((c) => `\`${placeName(c.path, c.line)}\`: ${c.text.trim()}`)),
    comments: here.map((c) => ({ path: c.path, line: c.line, removed: c.removed, text: c.text.trim() })),
  } satisfies BodyOf<'POST /shipping/review'>;
}

export const useReviewStore = defineStore('pull-reviews', () => {
  const { of, keep } = keptDrafts<ReviewDraft>('wallfacer-pull-reviews', EMPTY, (d) => !d.text.trim() && !d.comments.length && !d.dropped.length);

  const write = (id: string, text: string) => keep(id, { text });
  function comment(id: string, written: ReviewComment) {
    const { comments } = of(id);
    const [name, before] = [nameOfComment(written), comments.map(nameOfComment)];
    keep(id, { comments: before.includes(name) ? comments.map((c, i) => (before[i] === name ? { ...c, ...written } : c)) : [...comments, written] });
  }
  const remove = (id: string, name: string) => keep(id, { comments: of(id).comments.filter((c) => nameOfComment(c) !== name) });

  /** Makes a problem a part of the review, or leaves it out. */
  function decide(id: string, finding: ReviewFinding, take: boolean, files: readonly DiffFile[], same: boolean) {
    const problem = problemOf(finding);
    const { comments, dropped } = of(id);
    const others = dropped.filter((p) => p !== problem);
    if (!take) return keep(id, { comments: comments.filter((c) => c.problem !== problem), dropped: [...others, problem] });
    keep(id, { dropped: others });
    if (!comments.some((c) => c.problem === problem)) comment(id, commentOf(files, finding, same));
  }

  /**
   * Holds what was kept against what agents have found now. A problem that they find no more
   * leaves the review, unless the person has written on it. One that is still there moves
   * with its line.
   */
  function follow(id: string, reading: Reading, pull: Pull, files: readonly DiffFile[]) {
    if (reading.state !== 'done') return;
    const same = reading.head === pull.head;
    const now = new Map(reading.findings.map((f) => [problemOf(f), f]));
    const { comments } = of(id);
    const next = comments.flatMap((c) => {
      const finding = c.problem === undefined ? undefined : now.get(c.problem);
      if (finding && same) return [{ ...commentOf(files, finding, same), text: c.text, wrote: c.wrote }];
      return c.problem === undefined || finding || c.text !== c.wrote ? [c] : [];
    });
    if (JSON.stringify(next) !== JSON.stringify(comments)) keep(id, { comments: next });
  }

  async function post(place: PullPlace, pull: Pull, files: readonly DiffFile[], verdict: ReviewVerdict) {
    await call('POST /shipping/review', { body: reviewOf(place, pull, files, of(idOf(place)), verdict) });
    keep(idOf(place), EMPTY);
  }

  return { of, write, comment, remove, decide, follow, post };
});
