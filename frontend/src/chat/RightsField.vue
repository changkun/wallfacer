<script setup lang="ts">
// What the agents of the chats of a project may do on its board: ask for each change, or make it
// themselves. It is the same in all chats of the project on this computer. A team is not told of it.
import { computed } from 'vue';
import { fromServer, t } from '../i18n';
import { FIRST, useProjectsStore } from '../projects/projects';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';

const props = defineProps<{ project: string }>();
const projects = useProjectsStore();

const project = computed(() => projects.find(props.project) ?? projects.find(FIRST));
const held = computed(() => fromServer(project.value?.alone_held ?? ''));
const options = computed(() => [
  { value: 'ask', label: t('Ask first'), hint: t('You confirm each change of the board.') },
  { value: 'alone', label: t('On its own'), hint: held.value || t('Creates, starts and changes tasks. Cancelling still needs you.'), disabled: !!held.value },
]);
const chosen = computed(() => (project.value?.alone && !held.value ? 'alone' : 'ask'));
const choosing = useAction((to: string) => projects.change(project.value!.id, { alone: to === 'alone' }), { failed: t('The choice was not saved.') });
</script>

<template>
  <AppSelect
    v-if="project" small :model-value="chosen" :options="options" :aria-label="t('Board changes: {0}', chosen === 'ask' ? options[0]!.label : options[1]!.label)"
    :title="t('What the agent may do on the board')" :disabled="choosing.busy()" @update:model-value="choosing.run"
  />
</template>
