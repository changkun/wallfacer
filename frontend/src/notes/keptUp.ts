// The files of the notes can be edited by hand, and an agent writes in them, without
// a word to the console. So it reads them again while somebody looks at them.
import { useWhileSeen } from '../shipping/whileSeen';

const EVERY_MS = 30_000;
const WHILE_WRITING_MS = 3_000;

export function useKeptUp(reload: () => unknown, writing: () => boolean) {
  useWhileSeen(reload, EVERY_MS);
  useWhileSeen(() => { if (writing()) void reload(); }, WHILE_WRITING_MS);
}
