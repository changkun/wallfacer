<script setup lang="ts">
// What an agent shows for a requirement: a picture, or a command with what it printed.
import { computed } from 'vue';
import type { Requirement } from '../../api/types';
import { t } from '../../i18n';
import CommandLine from '../../ui/CommandLine.vue';

const props = defineProps<{ requirement: Requirement; name: string; picture?: string }>();
const outputs = computed(() => (props.requirement.before
  ? [{ title: t('Before'), text: props.requirement.before }, { title: t('After'), text: props.requirement.after }]
  : [{ title: '', text: props.requirement.after }]));
</script>

<template>
  <a v-if="picture" class="shown__picture" :href="picture" target="_blank" rel="noopener" title="Open the picture"><img :src="picture" :alt="name" loading="lazy"></a>
  <div v-else class="shown">
    <CommandLine :command="requirement.run ?? ''" />
    <template v-for="o in outputs" :key="o.title">
      <h4 v-if="o.title">{{ o.title }}</h4>
      <pre>{{ o.text }}</pre>
    </template>
  </div>
</template>

<style scoped>
.shown > h4 {
  margin: 8px 0 4px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.shown > pre {
  max-height: 260px;
  margin: 6px 0 0;
  overflow: auto;
  font: var(--fs-xs) / 1.55 var(--font-mono);
  letter-spacing: 0;
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.shown > h4 + pre {
  margin-top: 0;
}
.shown__picture,
.shown__picture > img {
  display: block;
  width: fit-content;
  max-width: 100%;
}
.shown__picture > img {
  max-height: 60vh;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
}
</style>
