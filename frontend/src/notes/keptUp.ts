// The files of the notes can be edited by hand, and an agent writes in them, without
// a word to the console. So it reads them again while somebody looks at them, and when
// others have written in one that they share.
import { watch } from 'vue';
import { useTeamStore } from '../team/team';
import { useWhileSeen } from '../ui/whileSeen';

const EVERY_MS = 30_000;
const WHILE_WRITING_MS = 3_000;

export function useKeptUp(reload: () => unknown, writing: () => boolean) {
  const team = useTeamStore();
  watch(() => team.board?.view.notes_at, () => { void reload(); });
  useWhileSeen(reload, EVERY_MS);
  useWhileSeen(() => { if (writing()) void reload(); }, WHILE_WRITING_MS);
}
