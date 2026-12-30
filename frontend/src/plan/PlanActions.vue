<script setup lang="ts">
// The plan's own controls in the bar, the same in all layouts, so that none of them moves
// when another is chosen. A list beside a spec has its search over it, all others have it here.
import { computed } from 'vue';
import AskField from '../chat/AskField.vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { t } from '../i18n';
import { NARROW, PHONE, useMedia } from '../lib/useSize';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import { oneThing } from '../ui/bar';
import BarSearch from '../ui/BarSearch.vue';
import InBar from '../ui/InBar.vue';
import SearchField from '../ui/SearchField.vue';
import PlanViewMenu from './PlanViewMenu.vue';
import StatusFilter from './StatusFilter.vue';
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
const phone = useMedia(PHONE);
const onePane = useMedia(NARROW);
/** The list is the page. Beside a spec it has its search over it. */
const listed = computed(() => props.layout === 'list' && onePane.value && !oneThing.value && !specs.none);
const find = computed(() => (props.layout === 'map' ? t('Find a spec or task') : t('Find a spec')));
const begin = () => chat.begin({ text: NEW_SPEC });
/** Without specs, the page beside the list has the button for the first one. */
const onPage = computed(() => specs.none && props.layout === 'list' && !specs.focusedTaskId);
</script>

<template>
  <InBar place="tools">
    <BarSearch v-if="layout !== 'list' || listed" :label="find" :text="words" @clear="words = ''"><SearchField v-model="words" :label="find" /></BarSearch>
    <StatusFilter v-if="listed" />
    <PlanViewMenu v-if="!nothing" :words="words" />
    <button v-if="!phone && !onPage" type="button" class="btn quiet" aria-label="New spec" @click="begin"><AppIcon name="add" :size="14" /> <span class="topbar__word">New</span></button>
  </InBar>
  <AskField v-if="!oneThing" label="Describe a feature" :also="(words) => NEW_SPEC + words" />
</template>
