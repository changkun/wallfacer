<script setup lang="ts">
// What a new agent can begin with: an empty form, or a template as one. Nothing is saved yet.
import { newLink } from '../lib/links';
import MarkTile from '../ui/MarkTile.vue';
import { markOf } from './marks';
import OverviewRow from './OverviewRow.vue';
import PageSection from './PageSection.vue';
import { TEMPLATES } from './templates';

defineProps<{ disabled?: boolean }>();
const emit = defineEmits<{ blank: [] }>();
</script>

<template>
  <PageSection title="Templates">
    <ul class="card rows templates">
      <OverviewRow name="Blank" :disabled="disabled" @open="emit('blank')"><template #mark><MarkTile name="" icon="file" quiet :size="24" /></template></OverviewRow>
      <OverviewRow v-for="t in TEMPLATES" :key="t.id" :to="{ ...newLink('agent'), query: { template: t.id } }" :name="t.title">
        <template #mark><MarkTile v-bind="markOf(t, t.title)" :size="24" /></template>
        {{ t.description }}
      </OverviewRow>
    </ul>
  </PageSection>
</template>

<style scoped>
.templates {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
