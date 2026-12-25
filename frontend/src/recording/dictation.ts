// How the console listens to somebody who speaks in place of typing. Nothing of it is kept.
import { watch } from 'vue';
import { request } from '../api/client';
import type { Dictation } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useDictationStore, type Speaking } from '../ui/dictation';
import { canRecord, listen } from './sound';

async function speak(): Promise<Speaking> {
  const parts: Int16Array<ArrayBuffer>[] = [];
  const listening = await listen(false, { samples: ({ me }) => parts.push(me), ended: () => {}, muted: () => {} });
  return {
    async text() {
      await listening.stop();
      const answer = await request('POST', '/api/speech', { body: new Blob(parts), headers: { 'Content-Type': 'application/octet-stream' } });
      return (await answer.json() as Dictation).text;
    },
    drop: () => { void listening.stop(); },
  };
}

/** Lets the fields for text offer it while something is chosen that writes down what is said. */
export function offerDictation() {
  const config = useConfigStore();
  const dictation = useDictationStore();
  watch(() => !!config.server?.speech && canRecord(), (can) => { dictation.listen = can ? speak : null; }, { immediate: true });
}
