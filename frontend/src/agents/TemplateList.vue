<script setup lang="ts">
// The agents that a person can begin with. A press opens one as a form; nothing is saved yet.
import { computed } from 'vue';
import { newLink } from '../lib/links';
import MarkTile from '../ui/MarkTile.vue';
import { markOf } from './marks';
import { TEMPLATES } from './templates';

const props = defineProps<{
  /** The names of the agents that there are; a template with the same name was used already. */
  taken?: ReadonlySet<string>;
}>();
const offered = computed(() => TEMPLATES.filter((t) => !props.taken?.has(t.title)));
</script>

<template>
  <section v-if="offered.length" class="picks" aria-label="Templates">
    <header class="picks__head"><h2>Templates</h2></header>
    <ul class="templates">
      <li v-for="t in offered" :key="t.id">
        <RouterLink class="template" :to="{ ...newLink('agent'), query: { template: t.id } }">
          <MarkTile v-bind="markOf(t, t.title)" :size="28" />
          <span class="template__words"><span class="template__name">{{ t.title }}</span> <span class="template__about">{{ t.description }}</span></span>
        </RouterLink>
      </li>
    </ul>
  </section>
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
  padding: 8px 10px;
  border-radius: var(--r-sm);
  color: var(--ink);
  font-size: var(--fs-base);
  line-height: 1.35;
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
