<script setup lang="ts">
// The files of agents and fleets that could not be used, for the person who
// edits them.
import type { DefinitionProblem } from '../api/types';
import { plural } from '../lib/format';
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ problems: DefinitionProblem[]; busy: boolean }>();
const emit = defineEmits<{ again: [] }>();
const KIND: Record<string, string> = { agent: 'Agent', flow: 'Fleet' };
</script>

<template>
  <section class="file-problems" role="alert">
    <header>
      <AppIcon name="alert" />
      <p>{{ plural(problems.length, 'file') }} could not be used, so what {{ problems.length > 1 ? 'they define' : 'it defines' }} is missing here.</p>
      <button type="button" class="btn ghost sm" :disabled="busy" @click="emit('again')">Look again</button>
    </header>
    <ul>
      <li v-for="p in problems" :key="`${p.kind} ${p.file}`"><strong>{{ KIND[p.kind] ?? 'File' }} {{ p.file }}</strong> {{ p.reason }}</li>
    </ul>
  </section>
</template>

<style scoped>
.file-problems {
  margin-bottom: 14px;
  padding: 10px 14px;
  border: 1px solid color-mix(in srgb, var(--warn) 35%, transparent);
  border-radius: var(--r-lg);
  background: var(--tint-amber);
  font-size: var(--fs-base);
}
.file-problems > header {
  display: flex;
  align-items: center;
  gap: 10px;
}
.file-problems > header > svg {
  flex: none;
  color: var(--warn-ink);
}
.file-problems > header > p {
  flex: 1;
  margin: 0;
}
.file-problems > ul {
  margin: 6px 0 0;
  padding: 0 0 0 26px;
  list-style: none;
  line-height: 1.5;
}
.file-problems li {
  overflow-wrap: anywhere;
}
.file-problems strong {
  margin-right: 6px;
  font-weight: var(--fw-medium);
}
</style>
