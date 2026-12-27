<script setup lang="ts">
// Looks for complete specs whose files have changed since. It runs by itself
// when the plan opens, and again when it is asked to. The slot is for what stands
// beside its button.
import { computed, onMounted, ref, watch } from 'vue';
import { api } from '../api/client';
import type { SpecStaleDismissed } from '../api/types';
import { onReturn, useConnection } from '../lib/connection';
import { plural } from '../lib/format';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { reason, useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';

const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const dialog = useDialogStore();
const connection = useConnection();

// Finding nothing is worth a word only when somebody asked.
const asked = ref(false);
const checking = ref(false);
const failed = ref('');
let last = 0;
async function check() {
  const mine = ++last;
  checking.value = true;
  failed.value = '';
  try {
    await specs.findStale();
  } catch (e) {
    if (mine === last) failed.value = `The specs were not checked. ${reason(e)}`;
  }
  if (mine === last) checking.value = false;
}
onMounted(check);
watch(() => workspace.foldersKey, check);
onReturn(() => { if (failed.value) void check(); });

const found = computed(() => specs.stale.length);
const result = computed(() => {
  if (checking.value) return '';
  if (failed.value) return connection.offline ? '' : failed.value;
  if (found.value) return `${plural(found.value, 'spec')} may be stale`;
  return asked.value ? 'No spec is stale' : '';
});

const dismissAll = useAction(async () => {
  await api<SpecStaleDismissed>('POST', inWorkspace('/specs/dismiss-stale-candidates'));
  await Promise.all([specs.fetchTree(), specs.findStale()]);
}, { failed: 'The notes were not dismissed.' });
async function askToDismiss() {
  const ok = await dialog.confirm({
    title: `Keep ${found.value === 1 ? 'this spec' : `these ${found.value} specs`} as complete?`,
    message: 'You confirm that they still describe the code. Their date of change becomes today, and their status stays.',
    confirmLabel: 'Keep as complete',
  });
  if (ok) await dismissAll.run();
}
</script>

<template>
  <div class="stale-check">
    <slot />
    <button type="button" class="icon-btn sm" :disabled="checking" title="Check for stale specs: complete ones whose files have changed since" aria-label="Check for stale specs" @click="asked = true; check()"><AppIcon :name="checking ? 'spinner' : 'refresh'" :size="13" /></button>
    <p v-if="result" class="stale-check__result" :role="failed ? 'alert' : 'status'">
      {{ result }} <button v-if="found" type="button" class="btn quiet" :disabled="dismissAll.busy()" @click="askToDismiss">Dismiss all</button>
    </p>
  </div>
</template>

<style scoped>
.stale-check {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
}
.stale-check__result {
  display: flex;
  flex: 1 0 100%;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
</style>
