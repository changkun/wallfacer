<script setup lang="ts">
// The plan's own controls in the bar, the same in all layouts, so that none of them moves
// when another is chosen. The list has its search over the specs, the others have it here.
import { computed } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import BarSearch from '../ui/BarSearch.vue';
import FootButton from '../ui/FootButton.vue';
import InBar from '../ui/InBar.vue';
import SearchField from '../ui/SearchField.vue';
import PlanViewMenu from './PlanViewMenu.vue';
import type { PlanView } from './view';

const props = defineProps<{
  layout: PlanView['layout'];
  /** There is nothing to show in another way. */
  nothing: boolean;
}>();
/** What is looked for. */
const words = defineModel<string>('words', { required: true });
const chat = useChatWindowStore();
const specs = useSpecStore();
const find = computed(() => (props.layout === 'map' ? 'Find a spec or task' : 'Find a spec'));
const begin = () => chat.begin({ text: NEW_SPEC });
/** Without specs, the page beside the list has the button for the first one. */
const onPage = computed(() => specs.none && props.layout === 'list' && !specs.focusedTaskId);
</script>

<template>
  <InBar place="tools">
    <BarSearch v-if="layout !== 'list'" :label="find" :width="200" :text="words" @clear="words = ''"><SearchField v-model="words" :label="find" /></BarSearch>
    <PlanViewMenu v-if="!nothing" :words="words" />
    <FootButton v-if="!onPage" label="New spec" @press="begin">
      <button type="button" class="btn quiet" aria-label="New spec" @click="begin"><AppIcon name="add" :size="14" /> <span class="topbar__word">New spec</span></button>
    </FootButton>
  </InBar>
</template>
