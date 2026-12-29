// What the reviewers of a review have voted.
import { ApiError } from '../../api/client';
import type { WorkVerdict } from '../../api/types.gen';
import { logoOf, modelName } from '../../models/models';
import { call } from '../../stores/call';
import { useConfigStore } from '../../stores/config';

/** The votes of a review, or null for one of an earlier version, which has only its text. */
export async function loadVerdict(task: string, run: string, signal?: AbortSignal): Promise<WorkVerdict | null> {
  try {
    return await call('GET /tasks/{id}/hooks/{run}/verdict', { id: task, run, signal });
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}

/** The logo and the name of a model that has reviewed. */
export function useReviewerMark() {
  const config = useConfigStore();
  return (model: string) => ({ logo: logoOf(config.server, model), name: modelName(config.server, model) });
}
