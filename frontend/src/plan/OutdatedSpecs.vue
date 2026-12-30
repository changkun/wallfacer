<script setup lang="ts">
// The specs whose code has changed since: how many there are, in one row that shows only
// them in the list.
import { computed, watch } from 'vue';
import { t, tn } from '../i18n';
import { useConnection } from '../lib/connection';
import { call } from '../stores/call';
import { useSpecStore } from '../stores/specs';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import StateGlyph from '../ui/StateGlyph.vue';
import { SPEC_STATUS } from './specStatus';

/** The list shows only them. */
const only = defineModel<boolean>({ required: true });

const specs = useSpecStore();
const dialog = useDialogStore();
const connection = useConnection();

const found = computed(() => specs.tree.filter((s) => s.state === 'stale').length);
/** Those that are taken for complete until somebody answers. */
const unanswered = computed(() => specs.stale.length);
watch(found, (n) => { if (!n) only.value = false; });

const keepAll = useAction(async () => {
  await call('POST /specs/dismiss-stale-candidates');
  await Promise.all([specs.fetchTree(), specs.findStale()]);
}, { failed: t('The specs were not updated.') });
async function ask() {
  const ok = await dialog.confirm({
    title: tn(unanswered.value, 'Dismiss {0} outdated spec?', 'Dismiss {0} outdated specs?'),
    message: t('They are marked as up to date. Today becomes their last change.'),
    confirmLabel: t('Dismiss'),
  });
  if (ok) await keepAll.run();
}
</script>

<template>
  <p v-if="specs.staleError && !connection.offline" class="outdated__failed" role="alert">The specs could not be compared with the code. {{ specs.staleError }}</p>
  <div v-else-if="found" class="outdated">
    <button type="button" class="outdated__row" title="The code has changed since" :aria-pressed="only" @click="only = !only">
      <StateGlyph :glyph="SPEC_STATUS.stale.glyph" label="" :size="14" />
      <span class="outdated__text">{{ tn(found, '{0} outdated spec', '{0} outdated specs') }}</span>
      <AppIcon :name="only ? 'close' : 'chevron-right'" :size="14" />
    </button>
    <button v-if="only && unanswered" type="button" class="btn quiet outdated__dismiss" title="Mark as up to date" :disabled="keepAll.busy()" @click="ask">Dismiss</button>
  </div>
</template>

<style scoped>
.outdated {
  position: relative;
}
.outdated__row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: var(--h-control);
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.outdated__row:hover {
  background: var(--bg-hover);
}
.outdated__row[aria-pressed="true"] {
  background: var(--bg-active);
}
.outdated__text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* In the row, before its cross. */
.outdated__dismiss {
  position: absolute;
  inset: 0 26px 0 auto;
  margin-block: auto;
}
.outdated__failed {
  margin: 0;
  padding: 4px 8px;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--err-ink);
}
</style>
