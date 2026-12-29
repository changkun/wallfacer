<script setup lang="ts">
// Chooses a project of the workspace.
import { computed } from 'vue';
import AppSelect from '../ui/AppSelect.vue';
import { choicesOf, useProjectsStore } from './projects';

const chosen = defineModel<string>({ required: true });
defineProps<{ small?: boolean; block?: boolean; disabled?: boolean; /** One of several controls in a line. */ inline?: boolean }>();

const projects = useProjectsStore();
const options = computed(() => choicesOf(projects.all, chosen.value));
</script>

<template>
  <AppSelect
    v-model="chosen" :options="options" aria-label="Project" :small="small" :block="block" :disabled="disabled"
    :inline="inline" icon="folder" :title="inline ? 'Project' : undefined" :usual="chosen === projects.forNew"
  />
</template>
