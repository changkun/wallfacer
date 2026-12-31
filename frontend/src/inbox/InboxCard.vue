<script setup lang="ts">
// One thing that waits for the person, on a phone: a card with all that can be done at once.
import { computed } from 'vue';
import { instant, roughly } from '../lib/format';
import ListCard from '../ui/ListCard.vue';
import { useEntry, type Entry } from './entry';
import InboxMark from './InboxMark.vue';
import InboxPlace from './InboxPlace.vue';
import InboxStep from './InboxStep.vue';
import InboxTask from './InboxTask.vue';

const props = defineProps<Entry>();
defineEmits<{ changed: [] }>();
const { isHere, task, title, why, project, workspace, open, outside } = useEntry(props);
const since = computed(() => roughly(props.now - instant(props.item.at)));
</script>

<template>
  <ListCard :name="title" :href="outside" :to="isHere ? item.path : undefined" :why="why.text" :title="why.title" :tone="why.tone" :at="since" @open="open">
    <template v-if="project || workspace" #place><InboxPlace :project="project" :workspace="workspace" :size="18" /></template>
    <template #mark><InboxMark :item="item" :task="task" /></template>
    <template v-if="item.event?.proposal" #below><InboxTask :task="item.event.proposal" :workspace="item.workspace" /></template>
    <InboxStep all :item="item" :task="task" :here="isHere" @open="open" @changed="$emit('changed')" />
  </ListCard>
</template>
