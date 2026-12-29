// What has to be true when the task is done, and what its agent shows for each of it. Whether
// that is enough is for the person to say, so nothing here is called passed.
import { computed, markRaw } from 'vue';
import { withAuthToken } from '../../api/client';
import type { Requirement, TaskRecord } from '../../api/types';
import { EVIDENCE } from '../../lib/labels';
import { plainText } from '../../lib/plainText';
import { call } from '../../stores/call';
import { inWorkspace } from '../../stores/openWorkspace';
import { useResource } from '../../ui/resource';
import type { Check, CheckSource } from './checks';
import RequirementShown from './RequirementShown.vue';

const shown = markRaw(RequirementShown);

export function useRequirementChecks(task: () => TaskRecord): CheckSource {
  const evidence = useResource(
    async (signal) => (await call('GET /tasks/{id}/evidence', { id: task().id, signal })).requirements,
    { reloadOn: [() => task().updated_at] },
  );
  const pictureOf = (r: Requirement) => withAuthToken(inWorkspace(`/tasks/${task().id}/evidence/${encodeURIComponent(r.file ?? '')}`));

  function checkOf(r: Requirement, i: number): Check {
    const name = plainText(r.says);
    const picture = r.by === 'picture' ? pictureOf(r) : undefined;
    return {
      key: `${i}:${r.says}`,
      name,
      note: r.why && plainText(r.why),
      // Once the work waits for the person, what nobody has checked is theirs to check.
      standing: r.by !== 'none' ? (r.old ? 'open' : 'shown') : task().status === 'waiting' ? 'unclear' : 'open',
      word: r.old ? 'Before the last change' : EVIDENCE[r.by],
      fixed: !!r.before && !r.old,
      picture,
      opens: r.by === 'none' ? undefined : { is: shown, props: { requirement: r, name, picture } },
    };
  }

  return {
    checks: computed(() => (evidence.data.value ?? []).map(checkOf)),
    of: evidence,
    failed: 'The requirements could not be loaded.',
    room: () => (task().evidence?.shown ?? 0) + (task().evidence?.not_checked ?? 0),
  };
}
