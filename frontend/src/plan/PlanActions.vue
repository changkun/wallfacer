<script setup lang="ts">
// The plan's own controls in the bar, the same in both layouts, so that none of them moves
// when the other is chosen. The list has its search over the specs, the map has it here.
import { computed } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import InBar from '../ui/InBar.vue';
import SearchField from '../ui/SearchField.vue';
import PlanDisplay from './PlanDisplay.vue';

const props = defineProps<{
  onMap: boolean;
  /** There is nothing to show in another way. */
  nothing: boolean;
}>();
/** What is looked for in the map. */
const words = defineModel<string>('words', { required: true });
const chat = useChatWindowStore();
const specs = useSpecStore();
/** Without specs, the page beside the list has the button for the first one. */
const onPage = computed(() => specs.none && !props.onMap && !specs.focusedTaskId);
</script>

<template>
  <InBar place="tools">
    <SearchField v-if="onMap" v-model="words" class="plan-search topbar__yields" label="Find a spec or task" />
    <PlanDisplay v-if="!nothing" />
    <button v-if="!onPage" type="button" class="btn quiet" aria-label="New spec" @click="chat.begin({ text: NEW_SPEC })"><AppIcon name="add" :size="14" /> <span class="topbar__word">New spec</span></button>
  </InBar>
</template>

<style scoped>
.plan-search {
  width: 200px;
}
</style>
