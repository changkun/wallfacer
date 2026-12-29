<script setup lang="ts">
// The agents that a person can begin with. A press opens one as a form; nothing is saved yet.
import { computed } from 'vue';
import { newLink } from '../lib/links';
import MarkTile from '../ui/MarkTile.vue';
import FilesMark from './FilesMark.vue';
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
    <ul class="picks__cards">
      <li v-for="t in offered" :key="t.id" class="card pick">
        <div class="pick__text pick__text--marked">
          <MarkTile v-bind="markOf(t, t.title)" :size="36" />
          <div>
            <h3><RouterLink class="pick__link" :to="{ ...newLink('agent'), query: { template: t.id } }">{{ t.title }}</RouterLink></h3>
            <p>{{ t.description }}</p>
          </div>
          <span class="pick__corner"><FilesMark :files="t.files" /></span>
        </div>
      </li>
    </ul>
  </section>
</template>
