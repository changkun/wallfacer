<script setup lang="ts">
// What can be new in the workspace, as one menu in the bar.
import { computed } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { barIsTight } from '../ui/bar';
import type { Made } from './entries';

const props = defineProps<{ /** There is a folder on the page that a file can be put into. */ files: boolean }>();
const emit = defineEmits<{ make: [Made] }>();
const chat = useChatWindowStore();

const items = computed<MenuItem<'page' | Made>[]>(() => [
  { id: 'page', label: t('Page'), icon: 'artifacts', hint: t('An agent makes it') },
  ...(props.files ? [{ id: 'file', label: t('File'), icon: 'file', separated: true }, { id: 'dir', label: t('Folder'), icon: 'folder' }] as const : []),
]);
function pick(what: 'page' | Made) {
  if (what === 'page') chat.begin({ text: t('Make a web page that shows ') });
  else emit('make', what);
}
</script>

<template>
  <AppMenu :items="items" label="New" icon="add" :button-class="barIsTight ? 'icon-btn' : 'btn quiet'" @select="pick">
    <template v-if="!barIsTight" #default><AppIcon name="add" :size="14" /> New</template>
  </AppMenu>
</template>
