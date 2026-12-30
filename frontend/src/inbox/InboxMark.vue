<script setup lang="ts">
// The mark of one thing in the Inbox: its state, or for what has none who has written it.
import { computed } from 'vue';
import type { Task } from '../api/types';
import type { InboxItem, InboxKind } from '../api/types.gen';
import { t } from '../i18n';
import type { Glyph } from '../lib/labels';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import StateGlyph from '../ui/StateGlyph.vue';

const props = defineProps<{ item: InboxItem; task?: Task }>();
const WRITTEN: Partial<Record<InboxKind, { icon: IconName; says: string }>> = {
  message: { icon: 'chat', says: t('Message') }, note: { icon: 'notes', says: t('Note') }, team: { icon: 'team', says: t('Team') },
};
const FAILED: InboxKind[] = ['branch', 'error', 'hook', 'release'];
const written = computed(() => WRITTEN[props.item.kind]);
const glyph = computed<Glyph>(() => (FAILED.includes(props.item.kind) || props.task?.status === 'failed' ? 'failed' : 'wait'));
</script>

<template>
  <span v-if="written" class="inbox-mark" role="img" :aria-label="written.says"><AppIcon :name="written.icon" :size="16" /></span>
  <StateGlyph v-else class="inbox-mark" :glyph="glyph" />
</template>

<style scoped>
.inbox-mark {
  display: grid;
  flex: none;
  color: var(--ink-3);
}
</style>
