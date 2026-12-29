<script setup lang="ts">
// What is seldom done with the spec that is open, in the bar over it.
import { computed } from 'vue';
import type { TaskRecord } from '../api/types';
import type { Spec } from '../stores/specs';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
import { specMenu } from './specMenu';
import type { SpecActions } from './useSpecActions';

const props = defineProps<{
  spec: Spec;
  /** The one that does its work, if it is known. */
  task: TaskRecord | null | undefined;
  actions: SpecActions;
}>();
const menu = computed(() => specMenu(props.spec, props.task, props.actions));
</script>

<template>
  <InBar place="tools"><BarMenu v-if="menu.items.length" :items="menu.items" label="More actions" :disabled="actions.busy()" @select="menu.run" /></InBar>
</template>
