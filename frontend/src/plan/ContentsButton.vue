<script setup lang="ts">
// Leads to a heading of the text that is open, from the bar over it. With room beside the text,
// it brings back the column with the contents.
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppPanel from '../ui/AppPanel.vue';
import { barIsTight, useBarPanel } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import ContentsList from './ContentsList.vue';
import type { Heading } from './useHeadings';

defineProps<{ headings: Heading[]; current: string; beside: boolean }>();
const emit = defineEmits<{ go: [id: string]; beside: [] }>();

const { open, button, anchor } = useBarPanel(() => ({ id: 'contents', label: t('Contents'), icon: 'bullets' }));
function go(id: string) {
  open.value = false;
  emit('go', id);
}
</script>

<template>
  <InBar place="tools">
    <button
      v-if="!barIsTight" ref="button" type="button" class="icon-btn" title="Contents" aria-label="Contents" :aria-expanded="beside ? undefined : open"
      @click="beside ? emit('beside') : (open = !open)"
    ><AppIcon name="bullets" /></button>
  </InBar>
  <AppPanel v-model:open="open" :anchor="anchor" align="end" label="Contents" to-look-at>
    <ContentsList class="contents-panel" :headings="headings" :current="current" @go="go" />
  </AppPanel>
</template>

<style scoped>
.contents-panel {
  width: min(320px, calc(100vw - 24px));
  box-sizing: border-box;
  padding: 6px;
}
</style>
