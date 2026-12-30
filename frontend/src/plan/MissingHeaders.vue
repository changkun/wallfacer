<script setup lang="ts">
// Offers to give the files without a spec header one, all at once.
import { computed, ref } from 'vue';
import { t, tn } from '../i18n';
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
      failed.push(t('“{0}”: {1}', nameOf(file), reason(e)));
    }
  }
  if (failed.length) void dialog.alert(failed.join('\n'), tn(failed.length, '{0} file could not be changed', '{0} files could not be changed'));
}, { failed: t('The headers were not added.') });

async function ask() {
  const ok = await dialog.confirm({
    title: tn(files.value.length, 'Add a spec header to {0} file?', 'Add a spec header to {0} files?'),
    message: t('Each becomes a draft spec. The text is not changed.'),
    confirmLabel: t('Add'),
  });
  if (ok) await add.run();
}
</script>

<template>
  <div v-if="files.length && !hidden" class="missing">
    <p>{{ tn(files.length, '{0} file has no spec header', '{0} files have no spec header') }}</p>
    <button type="button" class="btn quiet lead" :disabled="add.busy()" @click="ask">{{ add.busy() ? t('Adding…') : t('Add') }}</button>
    <button type="button" class="icon-btn sm" title="Don’t show again" aria-label="Don’t show again" @click="hide"><AppIcon name="close" :size="13" /></button>
  </div>
</template>

<style scoped>
.missing {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: var(--h-control);
  padding-left: 8px;
}
.missing p {
  flex: 1;
  min-width: 0;
  margin: 0;
  line-height: 1.4;
}
</style>
