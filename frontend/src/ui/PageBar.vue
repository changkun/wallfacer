<script setup lang="ts">
// The one bar over a page: the name of the page, what the page puts beside that and at the
// right (InBar), and in the default slot what is at hand on every page.
import { onScopeDispose, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { barIsTight, barWidth, nameInBar, pageHasHeading, places } from './bar';
import { useSize } from '../lib/useSize';

const props = defineProps<{ name?: string; /** Where the name leads. */ to?: string }>();
watch(() => props.name, (name = '') => { nameInBar.value = name; }, { immediate: true, flush: 'sync' });
onScopeDispose(() => {
  nameInBar.value = '';
  barWidth.value = 0;
});

const { beside, tools } = places;
const bar = ref<HTMLElement | null>(null);
const size = useSize(bar);
watch(() => size.width, (width) => { barWidth.value = width; }, { flush: 'sync' });
</script>

<template>
  <header ref="bar" class="topbar frost" :class="{ 'topbar--tight': barIsTight }">
    <slot name="before" />
    <component :is="pageHasHeading ? 'span' : 'h1'" v-if="name" class="topbar__name">
      <RouterLink v-if="to" :to="to">{{ name }}</RouterLink>
      <template v-else>{{ name }}</template>
    </component>
    <div ref="beside" class="topbar__beside" />
    <div ref="tools" class="topbar__tools" />
    <div class="topbar__always"><slot /></div>
  </header>
</template>
