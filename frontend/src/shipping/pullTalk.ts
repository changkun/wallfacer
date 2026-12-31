// What was written on GitHub about pull requests whose changes a page shows: what is on their
// lines, by its place among them, and the rest. GitHub does not say when there is more, so it is
// asked again while somebody looks.
import { computed } from 'vue';
import { ApiError } from '../api/client';
import type { PullReview, PullReviews, ReviewComment } from '../api/types.gen';
import { call } from '../stores/call';
import { placeOfCode, type DiffFile } from '../task/open/diff';
import { keepFresh } from '../ui/keepFresh';
import { useResource } from '../ui/resource';

export interface TalkedPull {
  folder: string;
  number: number;
  /** What the changes call its repository. */
  repository: string;
}
export interface LineTalk {
  pull: TalkedPull;
  author: string;
  at: string;
  comment: ReviewComment;
}

/** How often GitHub is asked while somebody looks. */
export const TALK_EVERY_MS = 60_000;
/** One that was merged or closed meanwhile, or that nobody can ask GitHub about: the shipping of the task says so. */
const hasNone = (e: unknown) => e instanceof ApiError && ['pull_request_not_open', 'github_not_connected', 'github_not_set_up', 'repository_not_on_github'].includes(e.code);

/** Whether a review says something beside its comments on lines. */
export const saysMore = ({ text, changes, approves }: PullReview) => !!text || changes || approves;
/** How much was written, with the comments on lines and the replies. */
export const sizeOfTalk = ({ reviews, comments }: PullReviews) => comments.length + reviews.reduce((n, r) => n + (saysMore(r) ? 1 : 0) + r.comments.reduce((m, c) => m + 1 + c.replies.length, 0), 0);

export function usePullTalk(pulls: () => readonly TalkedPull[], files: () => readonly DiffFile[]) {
  const names = computed(() => pulls().map((p) => `${p.folder}\n${p.number}`).join('\n'));
  const all = keepFresh(useResource(async (signal) => {
    const read = pulls().map(async (pull) => {
      try {
        return { pull, said: await call('GET /shipping/reviews', { query: { folder: pull.folder, number: pull.number }, signal }) };
      } catch (e) {
        if (hasNone(e)) return null;
        throw e;
      }
    });
    return (await Promise.all(read)).filter((one) => one !== null);
  }, { reloadOn: [names] }), () => pulls().length > 0, TALK_EVERY_MS);

  const placeIn = (pull: TalkedPull, comment: ReviewComment) => placeOfCode(files(), { repository: pull.repository, ...comment });
  const placed = computed(() => {
    const at = new Map<string, LineTalk[]>();
    for (const { pull, said } of all.data.value ?? []) {
      for (const review of said.reviews) {
        for (const comment of review.comments) {
          const place = placeIn(pull, comment);
          if (place) at.set(place, [...at.get(place) ?? [], { pull, author: review.author, at: review.at, comment }]);
        }
      }
    }
    return at;
  });
  /** What is not on a line of the changes, by the pull requests about which there is something. */
  const beside = computed(() => (all.data.value ?? []).map(({ pull, said }) => (
    { pull, said: { ...said, reviews: said.reviews.map((r) => ({ ...r, comments: r.comments.filter((c) => !placeIn(pull, c)) })) } })).filter(({ said }) => sizeOfTalk(said)));
  return { all, placed, beside };
}
