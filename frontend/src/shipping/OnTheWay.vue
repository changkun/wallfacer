<script setup lang="ts">
// Work on its way to a branch that needs nobody at present.
import { computed } from 'vue';
import { plural } from '../lib/format';
import ComingRow from './ComingRow.vue';
import { factOf, type Page } from './facts';
import { sorted } from './needs';
import ShippingFold from './ShippingFold.vue';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page }>();
defineEmits<{ changed: [] }>();
const several = computed(() => props.page.repositories.length > 1);
const works = computed(() => sorted(props.page));
/** The host was asked for the newest only. */
const unseen = computed(() => props.page.others_total - props.page.others.length);
const about = computed(() => {
  const { own, others } = works.value;
  const theirs = others.length + unseen.value;
  // One piece of work is followed without opening the line.
  if (own.length === 1 && !theirs) return `${own[0]!.work.task?.title || 'One task'}: ${factOf(own[0]!.work, own[0]!.repository.branch).text}`;
  return [own.length && plural(own.length, 'task'), theirs && `${theirs} by others`].filter(Boolean).join(' and ');
});
</script>

<template>
  <ShippingFold v-if="works.own.length || works.others.length" title="On the way" :about="about">
    <ul v-if="works.own.length" class="on-the-way">
      <ComingRow v-for="{ work, repository } in works.own" :key="`${work.repository} ${work.task?.id}`" :work="work" :repository="repository" :several="several" @changed="$emit('changed')" />
    </ul>
    <ShippingSection v-if="works.others.length" title="By others" :about="unseen > 0 ? `the last ${page.others.length} of ${page.others_total}` : undefined">
      <ComingRow v-for="{ work, repository } in works.others" :key="`${work.repository} ${work.pull?.number}`" :work="work" :repository="repository" :several="several" @changed="$emit('changed')" />
    </ShippingSection>
  </ShippingFold>
</template>

<style scoped>
.on-the-way {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
