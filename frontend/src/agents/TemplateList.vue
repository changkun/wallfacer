<script setup lang="ts">
// What a new agent can begin with: an empty form, or a template as one. Nothing is saved yet.
import { newLink } from '../lib/links';
import MarkTile from '../ui/MarkTile.vue';
import { markOf } from './marks';
import PageSection from './PageSection.vue';
import { TEMPLATES } from './templates';

defineProps<{ disabled?: boolean }>();
const emit = defineEmits<{ blank: [] }>();
</script>

<template>
  <PageSection title="Templates">
    <ul class="templates">
      <li>
        <button type="button" class="template" :disabled="disabled" @click="emit('blank')">
          <MarkTile name="" icon="add" quiet :size="28" />
          Blank
        </button>
      </li>
      <li v-for="t in TEMPLATES" :key="t.id">
        <RouterLink class="template" :to="{ ...newLink('agent'), query: { template: t.id } }">
          <MarkTile v-bind="markOf(t, t.title)" :size="28" />
          <span class="template__words"><span class="template__name">{{ t.title }}</span> <span class="template__about">{{ t.description }}</span></span>
        </RouterLink>
      </li>
    </ul>
  </PageSection>
</template>

<style scoped>
.templates {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 220px), 1fr));
  gap: 2px 12px;
  margin: 0 -10px;
  padding: 0;
  list-style: none;
}
.template {
  display: flex;
  align-items: center;
  gap: 10px;
  box-sizing: border-box;
  width: 100%;
  padding: 8px 10px;
  border-radius: var(--r-sm);
  color: var(--ink);
  font-size: var(--fs-base);
  line-height: 1.35;
  text-align: left;
  text-decoration: none;
}
.template:hover {
  background: var(--bg-hover);
}
.template__words {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.template__about {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
