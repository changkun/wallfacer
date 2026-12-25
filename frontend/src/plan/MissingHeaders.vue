<script setup lang="ts">
// Offers to give the files without a spec header one, all at once.
import { computed, ref } from 'vue';
import { plural } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import { useSpecStore } from '../stores/specs';
import { reason, useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import { nameOf } from './specStatus';
import { transition } from './useSpecActions';

const KEY = 'wallfacer-spec-migrate-dismissed';

const specs = useSpecStore();
const dialog = useDialogStore();
const hidden = ref(getStored(KEY) === 'true');
const files = computed(() => specs.tree.filter((n) => n.spec.doc));

function hide() {
  hidden.value = true;
  setStored(KEY, 'true');
}

const add = useAction(async () => {
  const failed: string[] = [];
  for (const file of files.value) {
    try {
      await transition('migrate', file);
    } catch (e) {
      failed.push(`“${nameOf(file)}”: ${reason(e)}`);
    }
  }
  if (failed.length) void dialog.alert(failed.join('\n'), `${plural(failed.length, 'file')} got no header`);
}, { failed: 'The headers were not added.' });

async function ask() {
  const ok = await dialog.confirm({
    title: `Add a spec header to ${plural(files.value.length, 'file')}?`,
    message: 'Each becomes a draft that can be validated and dispatched. The text stays as it is.',
    confirmLabel: 'Add headers',
  });
  if (ok) await add.run();
}
</script>

<template>
  <div v-if="files.length && !hidden" class="missing">
    <p>{{ files.length === 1 ? '1 file has no spec header and is shown as a document.' : `${files.length} files have no spec header and are shown as documents.` }}</p>
    <button type="button" class="btn sm ghost" :disabled="add.busy()" @click="ask">{{ add.busy() ? 'Adding…' : 'Add headers' }}</button>
    <button type="button" class="icon-btn sm" title="Do not offer this again" aria-label="Do not offer this again" @click="hide"><AppIcon name="close" :size="13" /></button>
  </div>
</template>

<style scoped>
.missing {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 8px 10px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: var(--bg-card);
}
.missing p {
  flex: 1 0 100%;
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
.missing .icon-btn {
  margin-left: auto;
}
</style>
