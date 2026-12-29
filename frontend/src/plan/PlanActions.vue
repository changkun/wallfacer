<script setup lang="ts">
// The plan's own controls in the bar, the same in both layouts, so that none of them moves
// when the other is chosen. The list has its search over the specs, the map has it here.
import { computed } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import BarSearch from '../ui/BarSearch.vue';
import FootButton from '../ui/FootButton.vue';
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
const begin = () => chat.begin({ text: NEW_SPEC });
/** Without specs, the page beside the list has the button for the first one. */
const onPage = computed(() => specs.none && !props.onMap && !specs.focusedTaskId);
</script>

<template>
  <InBar place="tools">
    <BarSearch v-if="onMap" label="Find a spec or task" :width="200" :text="words" @clear="words = ''"><SearchField v-model="words" label="Find a spec or task" /></BarSearch>
    <PlanDisplay v-if="!nothing" />
    <FootButton v-if="!onPage" label="New spec" @press="begin">
      <button type="button" class="btn quiet" aria-label="New spec" @click="begin"><AppIcon name="add" :size="14" /> <span class="topbar__word">New spec</span></button>
    </FootButton>
  </InBar>
</template>
