<script setup lang="ts">
// The chat that the page shows, in the bar: its name, the way to the others, and what can be done with it.
import { computed, ref, watch } from 'vue';
import { t } from '../i18n';
import { usePageHeading } from '../ui/bar';
import BarHeading from '../ui/BarHeading.vue';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
import RenameField from '../ui/RenameField.vue';
import { useChatActions, useChatCost, type ChatAction } from './chatActions';
import { useChatStore } from './chats';
import HistoryButton from './HistoryButton.vue';
import { isNew } from './talks';

const props = defineProps<{ chat: string; /** The others are shown now. */ history: boolean }>();
const emit = defineEmits<{ history: [] }>();

const chats = useChatStore();
const name = computed(() => (props.history ? t('Chats') : chats.nameOf(props.chat)));
usePageHeading(() => true);

const renaming = ref(false);
watch(() => [props.chat, props.history], () => { renaming.value = false; });
const spent = useChatCost(() => props.chat);
const { items, act, busy } = useChatActions();
function chosen(what: ChatAction) {
  if (what === 'rename') renaming.value = true;
  else void act(props.chat, what);
}
</script>

<template>
  <InBar place="beside">
    <RenameField v-if="renaming" :name="name" label="Chat name" failed="The chat was not renamed." :rename="(to) => chats.rename(chat, to)" @done="renaming = false" />
    <BarHeading v-else :name="name" />
  </InBar>
  <InBar place="tools">
    <HistoryButton :on="history" @press="emit('history')" />
    <BarMenu v-if="!isNew(chat) && !history" :items="items(chat, { move: true, spent: spent.text.value })" :label="t('More for “{0}”', name)" :disabled="busy(chat)" @select="chosen" />
  </InBar>
</template>
