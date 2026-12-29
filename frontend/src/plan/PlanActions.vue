<script setup lang="ts">
// The plan's own controls in the bar, the same in both layouts, so that none of them moves
// when the other is chosen. The list has its search over the specs, the map has it here.
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import AppIcon from '../ui/AppIcon.vue';
import InBar from '../ui/InBar.vue';
import SearchField from '../ui/SearchField.vue';
import PlanDisplay from './PlanDisplay.vue';

defineProps<{ onMap: boolean }>();
/** What is looked for in the map. */
const words = defineModel<string>('words', { required: true });
const chat = useChatWindowStore();
</script>

<template>
  <InBar place="tools">
    <SearchField v-if="onMap" v-model="words" class="plan-search topbar__yields" label="Find a spec or task" />
    <PlanDisplay />
    <button type="button" class="btn quiet" aria-label="New spec" @click="chat.begin({ text: NEW_SPEC })"><AppIcon name="add" :size="14" /> <span class="topbar__word">New spec</span></button>
  </InBar>
</template>

<style scoped>
.plan-search {
  width: 200px;
}
</style>
