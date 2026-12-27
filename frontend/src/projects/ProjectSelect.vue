<script setup lang="ts">
// Chooses a project. One that is closed is offered only while it is the one chosen.
import { computed } from 'vue';
import AppSelect from '../ui/AppSelect.vue';
import { useProjectsStore } from './projects';

const chosen = defineModel<string>({ required: true });
defineProps<{ small?: boolean; block?: boolean; disabled?: boolean }>();

const projects = useProjectsStore();
const options = computed(() => projects.all.filter((p) => !p.closed || p.id === chosen.value).map((p) => ({ value: p.id, label: p.name })));
</script>

<template>
  <AppSelect v-model="chosen" :options="options" aria-label="Project" :small="small" :block="block" :disabled="disabled" />
</template>
