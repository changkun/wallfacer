<script setup lang="ts">
// What a person should know about the spec before reading it, and what to do.
import { RouterLink } from 'vue-router';
import type { SpecStaleCandidate } from '../api/types';
import { fileLink } from '../lib/links';
import type { Spec } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import { isFile, shortened } from './specPath';
import type { SpecActions } from './useSpecActions';

defineProps<{ spec: Spec; stale?: SpecStaleCandidate; /** What speaks against its next step, or has to be done first. */ note?: string; actions: SpecActions }>();
</script>

<template>
  <div class="notices">
    <p v-if="note" class="notice" role="status"><span class="notice__text">{{ note }}</span></p>
    <template v-if="spec.spec.status !== 'archived'">
      <div v-if="stale" class="notice notice--warn" role="status">
        <AppIcon name="warning" :size="14" />
        <span class="notice__text">
          Changed since this spec was updated:
          <template v-for="(file, i) in stale.files" :key="file"><template v-if="i">, </template><component :is="isFile(file) ? RouterLink : 'span'" :to="isFile(file) ? fileLink(`${spec.workspace}/${file}`) : undefined" :class="{ link: isFile(file) }" :title="file">{{ shortened(file) }}</component></template>.
        </span>
        <button type="button" class="btn quiet" :disabled="actions.busy()" @click="actions.markStale(spec)">Mark stale</button>
        <button type="button" class="btn quiet" title="Mark as up to date" :disabled="actions.busy()" @click="actions.keepAsIs(spec)">Dismiss</button>
      </div>
      <div v-if="spec.spec.testing_pending" class="notice notice--warn" role="status">
        <AppIcon name="warning" :size="14" />
        <span class="notice__text">The work could not be checked against the spec: {{ spec.spec.testing_pending }}</span>
        <button type="button" class="btn quiet" :disabled="actions.busy()" @click="actions.markComplete(spec)">Complete</button>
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
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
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
</style>
