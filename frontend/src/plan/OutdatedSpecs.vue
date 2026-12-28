<script setup lang="ts">
// Finished specs whose code has changed since: how many there are, in one row that shows only
// them in the list. It looks when the plan opens, and again while somebody looks at it.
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
import { useWhileSeen } from '../ui/whileSeen';

/** The list shows only them. */
const only = defineModel<boolean>({ required: true });

const EVERY_MS = 5 * 60_000;
const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const dialog = useDialogStore();
const connection = useConnection();

const failed = ref('');
let last = 0;
async function check() {
  const mine = ++last;
  failed.value = '';
  try {
    await specs.findStale();
  } catch (e) {
    if (mine === last) failed.value = `The specs were not compared with the code. ${reason(e)}`;
  }
}
onMounted(check);
useWhileSeen(check, EVERY_MS);
watch(() => workspace.foldersKey, check);
onReturn(() => { if (failed.value) void check(); });

const found = computed(() => specs.stale.length);
watch(found, (n) => { if (!n) only.value = false; });
const them = computed(() => (found.value === 1
  ? { are: 'It is still right', their: 'Its', question: 'Is this spec still right?' }
  : { are: 'They are still right', their: 'Their', question: `Are these ${found.value} specs still right?` }));

const keepAll = useAction(async () => {
  await api<SpecStaleDismissed>('POST', inWorkspace('/specs/dismiss-stale-candidates'));
  await Promise.all([specs.fetchTree(), specs.findStale()]);
}, { failed: 'This was not saved.' });
async function ask() {
  const ok = await dialog.confirm({
    title: them.value.question,
    message: 'You confirm that they describe the code as it is now. Their date of change becomes today, and they stay complete.',
    confirmLabel: them.value.are,
  });
  if (ok) await keepAll.run();
}
</script>

<template>
  <p v-if="failed && !connection.offline" class="outdated__failed" role="alert">{{ failed }}</p>
  <div v-else-if="found" class="outdated">
    <button type="button" class="outdated__row" :aria-pressed="only" @click="only = !only">
      <span class="outdated__dot" aria-hidden="true" />
      <span class="outdated__text"><strong>{{ plural(found, 'finished spec') }}</strong> <small>{{ them.their }} code has changed since</small></span>
      <AppIcon :name="only ? 'close' : 'chevron-right'" :size="13" />
    </button>
    <button v-if="only" type="button" class="btn quiet" :disabled="keepAll.busy()" @click="ask">{{ them.are }}</button>
  </div>
</template>

<style scoped>
.outdated {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}
.outdated__row {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 7px 10px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  color: var(--ink-3);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.outdated__row:hover,
.outdated__row[aria-pressed='true'] {
  border-color: var(--ink-4);
}
.outdated__dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--warn);
}
.outdated__text {
  flex: 1;
  display: grid;
  min-width: 0;
  line-height: 1.35;
}
.outdated__text strong {
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.outdated__text small {
  font-size: var(--fs-sm);
}
.outdated__failed {
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--err-ink);
}
</style>
