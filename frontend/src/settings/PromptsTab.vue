<script setup lang="ts">
// What Wallfacer tells its agents. Each text comes with Wallfacer until it is changed here; the
// changed one is kept in a file of the settings folder.
import { computed, ref } from 'vue';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';
import PromptRow from './PromptRow.vue';
import { useUnsaved } from './unsaved';

/** In the order in which the work comes to them. */
const NAMES: Record<string, string> = {
  task_prompt_refine: t('Refine'),
  title: t('Title'),
  review: t('Review'),
  conflict_resolution: t('Conflicts'),
  commit_message: t('Commit'),
  oversight: t('Summary'),
  spec_system_empty: t('Plan, no specs'),
  spec_system_nonempty: t('Plan'),
};
const nameOf = (id: string) => NAMES[id] ?? id.replaceAll('_', ' ').replace(/^./, (c) => c.toUpperCase());

const prompts = useResource((signal) => call('GET /api/system-prompts', { signal }));
const order = Object.keys(NAMES);
const place = (id: string) => (order.indexOf(id) + order.length + 1) % (order.length + 1);
const sorted = computed(() => [...(prompts.data.value ?? [])].sort((a, b) => place(a.name) - place(b.name)));

/** What is typed and not saved, by the prompt. */
const drafts = ref<Record<string, string | undefined>>({});
useUnsaved(() => Object.values(drafts.value).some((text) => text !== undefined), t('Your changes to the instructions are lost.'));

const config = useConfigStore();
const folder = computed(() => (sorted.value.some((p) => p.has_override) ? config.server?.prompts_dir : ''));
</script>

<template>
  <LoadState :of="prompts" failed="The instructions could not be loaded." :lines="8">
    <SettingsCard title="Instructions" bare>
      <PromptRow v-for="p in sorted" :key="p.name" v-model="drafts[p.name]" :of="p" :name="nameOf(p.name)" :reload="prompts.reload" />
      <template v-if="folder" #foot><p class="prompts__place">Changed instructions are in {{ folder }}</p></template>
    </SettingsCard>
  </LoadState>
</template>

<style scoped>
.prompts__place {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.45;
  overflow-wrap: anywhere;
}
</style>
