// What has to be true when the task is done, and what its agent shows for each of it. Whether
// that is enough is for the person to say, so nothing here is called passed.
import { computed, markRaw } from 'vue';
import { withAuthToken } from '../../api/client';
import type { Requirement, TaskRecord } from '../../api/types';
import { fromServer, t } from '../../i18n';
import { EVIDENCE } from '../../lib/labels';
import { plainText } from '../../lib/plainText';
import { call } from '../../stores/call';
import { inWorkspace } from '../../stores/openWorkspace';
import { useResource } from '../../ui/resource';
import { OUTDATED, type Check, type CheckSource, type Standing } from './checks';
import { waitsForHost } from '../../landing/line';
import { isWorking } from '../../lib/taskStatus';
import RequirementShown from './RequirementShown.vue';

const shown = markRaw(RequirementShown);

export function useRequirementChecks(task: () => TaskRecord): CheckSource {
  const evidence = useResource(
    async (signal) => (await call('GET /tasks/{id}/evidence', { id: task().id, signal })).requirements,
    { reloadOn: [() => task().updated_at] },
  );
  const pictureOf = (r: Requirement) => withAuthToken(inWorkspace(`/tasks/${task().id}/evidence/${encodeURIComponent(r.file ?? '')}`));

  /** Once the work waits for the person, what nobody has checked on it as it is now is theirs to check. */
  const isJudged = () => task().status === 'waiting' && !waitsForHost(task());
  const unchecked = (): Standing => (isJudged() ? 'unclear' : 'open');

  function checkOf(r: Requirement, i: number): Check {
    const name = plainText(r.says);
    const picture = r.by === 'picture' ? pictureOf(r) : undefined;
    return {
      key: `${i}:${r.says}`,
      name,
      note: r.why && plainText(fromServer(r.why)),
      standing: r.by === 'none' || r.old ? unchecked() : 'shown',
      word: r.old ? OUTDATED : EVIDENCE[r.by],
      picture,
      fix: r.old ? `“${r.says}” was not checked since the last change.` : r.by === 'none' ? `“${r.says}” was not checked.` : undefined,
      opens: r.by === 'none' ? undefined : { is: shown, props: { requirement: r, name, picture } },
    };
  }

  return {
    checks: computed(() => (task().evidence?.nothing && !isWorking(task())
      ? [{ key: 'nothing', name: t('Changes'), standing: unchecked(), word: EVIDENCE.none, fix: 'The changes were not checked.' }]
      : (evidence.data.value ?? []).map(checkOf))),
    of: evidence,
    failed: t('The requirements could not be loaded.'),
    room: () => {
      const { shown: proven = 0, not_checked: open = 0 } = task().evidence ?? {};
      return isJudged() ? { open, rest: proven } : { open: 0, rest: proven + open };
    },
  };
}
