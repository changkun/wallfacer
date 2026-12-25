<script setup lang="ts">
// What a person should know about the spec before reading it, and what to do.
import type { SpecStaleCandidate } from '../api/types';
import type { Spec } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import { shortened } from './specPath';
import type { SpecActions } from './useSpecActions';

defineProps<{ spec: Spec; stale?: SpecStaleCandidate; next: string; actions: SpecActions }>();
</script>

<template>
  <div class="notices">
    <p v-if="next" class="notice" role="status"><span class="notice__text"><strong v-if="!spec.spec.doc">Next</strong> {{ next }}</span></p>
    <div v-if="spec.spec.status === 'archived'" class="notice" role="status">
      <AppIcon name="archive" :size="14" />
      <span class="notice__text">Archived: it can only be read, and is left out of the list and of the checks.</span>
      <button type="button" class="btn sm ghost" :disabled="actions.busy()" @click="actions.unarchive(spec)">Unarchive</button>
    </div>
    <template v-else>
      <div v-if="stale" class="notice notice--warn" role="status">
        <AppIcon name="warning" :size="14" />
        <span class="notice__text">
          This spec may be stale. Changed since it was last updated:
          <template v-for="(file, i) in stale.files" :key="file"><template v-if="i">, </template><code :title="file">{{ shortened(file) }}</code></template>.
        </span>
        <button type="button" class="btn sm ghost" :disabled="actions.busy()" @click="actions.markStale(spec)">Mark as stale</button>
        <button type="button" class="btn sm ghost" :disabled="actions.busy()" title="The spec still describes the code" @click="actions.keepAsIs(spec)">Dismiss</button>
      </div>
      <div v-if="spec.spec.testing_pending" class="notice notice--warn" role="status">
        <AppIcon name="warning" :size="14" />
        <span class="notice__text">The work could not be compared with the spec: {{ spec.spec.testing_pending }}</span>
        <button type="button" class="btn sm ghost" :disabled="actions.busy()" @click="actions.markComplete(spec)">Mark as complete</button>
      </div>
    </template>
  </div>
</template>

<style scoped>
.notices {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  margin: 0;
  padding: 8px 12px;
  border-radius: var(--r-md);
  background: var(--bg-sunk);
  font-size: var(--fs-base);
  line-height: 1.45;
  color: var(--ink-2);
}
.notice--warn {
  background: var(--tint-amber);
}
.notice__text {
  flex: 1 1 220px;
  min-width: 0;
  overflow-wrap: anywhere;
}
.notice strong {
  margin-right: 6px;
  color: var(--ink);
}
.notice code {
  font-family: var(--font-mono);
  font-size: 12px;
}
</style>
