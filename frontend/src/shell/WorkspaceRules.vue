<script setup lang="ts">
// The rules of the organization that hold for the open workspace. They are read here and
// changed at the server.
import { computed } from 'vue';
import type { BoardRules } from '../api/types';
import { basename } from '../lib/paths';
import RuleList from '../rules/RuleList.vue';
import { LANDS } from '../shipping/choices';

const props = defineProps<{ of: BoardRules }>();
const notes = computed(() => ({
  land: Object.entries(props.of.lands ?? {}).map(([folder, way]) => `Work in ${basename(folder)} lands ${LANDS[way]}, in place of what is chosen under Shipping.`).join(' '),
}));
</script>

<template>
  <div class="card"><RuleList :rules="of.rules" :notes="notes" /></div>
</template>
