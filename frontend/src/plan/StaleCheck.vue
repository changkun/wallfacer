<script setup lang="ts">
// Looks for complete specs whose files have changed since. It runs by itself
// when the plan opens, and again when it is asked to.
import { computed, onMounted, ref, watch } from 'vue';
import { api } from '../api/client';
import type { SpecStaleDismissed } from '../api/types';
import { onReturn, useConnection } from '../lib/connection';
import { plural } from '../lib/format';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { reason, useAction } from '../ui/action';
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
  if (found.value) return `${plural(found.value, 'spec')} may be stale: files they affect have changed.`;
  return asked.value ? 'No complete spec is stale.' : '';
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
    <button type="button" class="btn quiet at-edge" :disabled="checking" title="Find complete specs whose files have changed since" @click="asked = true; check()">{{ checking ? 'Checking…' : 'Check for stale specs' }}</button>
    <button v-if="found && !checking" type="button" class="btn quiet" :disabled="dismissAll.busy()" @click="askToDismiss">Dismiss all</button>
    <p v-if="result" class="stale-check__result" :role="failed ? 'alert' : 'status'">{{ result }}</p>
  </div>
</template>

<style scoped>
.stale-check {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.stale-check__result {
  flex: 1 0 100%;
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
</style>
