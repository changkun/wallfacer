<script setup lang="ts">
// One thing that the person was told: what, where and when. A press opens the page that it is about.
import { computed } from 'vue';
import type { Notice } from '../api/types';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { useOpenPage } from '../stores/openPage';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { noticeText, titleOf } from './said';

const props = defineProps<{ notice: Notice; now: number }>();
const workspaces = useWorkspacesStore();
const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
const title = computed(() => titleOf(props.notice));
const text = computed(() => noticeText(props.notice.text ?? ''));
const workspace = computed(() => (props.notice.workspace && workspaces.workspaces.length > 1 ? workspaces.nameOf(props.notice.workspace) : ''));
</script>

<template>
  <li>
    <component
      :is="notice.path ? 'button' : 'div'" :type="notice.path && 'button'" class="list-row told-row" :title="[title, text].filter(Boolean).join('\n')"
      @click="notice.path && opening.run(notice.path, notice.workspace)"
    >
      <AppIcon name="bell" :size="16" />
      <span class="told-row__words"><span class="list-row__name">{{ title }}</span> <span v-if="text" class="list-row__beside">{{ text }}</span></span>
      <span v-if="workspace" class="told-row__at told-row__where">{{ workspace }}</span>
      <time class="told-row__at" :datetime="notice.at" :title="dateTime(notice.at, now)">{{ ago(notice.at, now) }}</time>
    </component>
  </li>
</template>

<style scoped>
.told-row {
  border: none;
  background: none;
  font: inherit;
  text-align: left;
}
.told-row__words {
  display: flex;
  flex: 1;
  align-items: center;
  gap: var(--gap-inline);
  min-width: 0;
}
.told-row__at {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.told-row__where {
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* On a phone the text has a line of its own. */
@media (max-width: 600px) {
  .told-row {
    align-items: flex-start;
    padding-block: 9px;
  }
  .told-row > svg {
    margin-top: calc((1lh - 16px) / 2);
  }
  .told-row__words {
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
  }
  .told-row__words > * {
    max-width: 100%;
  }
  .told-row__where {
    display: none;
  }
}
</style>
