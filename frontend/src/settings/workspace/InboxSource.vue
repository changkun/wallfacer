<script setup lang="ts">
// One source of what comes to the Inbox: where that is from, the label of the issues that count,
// and what is done with them. An agent reads what comes, unless the source is off.
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import type { Workspace } from '../../api/types';
import type { InboxSource, InboxSources, InboxTakes, IssueTracker } from '../../api/types.gen';
import { fromServer, t } from '../../i18n';
import { TRACKER } from '../../lib/labels';
import { SHIPPING } from '../../lib/links';
import { call } from '../../stores/call';
import { useOpenPage } from '../../stores/openPage';
import { at } from '../../stores/openWorkspace';
import { useAction } from '../../ui/action';
import AppSegments from '../../ui/AppSegments.vue';

const props = defineProps<{ source: InboxSource; workspace: Workspace; /** The organization whose rule has the person asked in any case. */ heldBy: string }>();
const emit = defineEmits<{ changed: [InboxSources] }>();

const NAME = { github: t('GitHub issues'), linear: t('Linear issues'), errors: t('Errors in production') };
const CHOICES: { value: InboxTakes; label: string }[] = [
  { value: 'off', label: t('Off') }, { value: 'ask', label: t('Ask me first') }, { value: 'create', label: t('Create task', { as: 'choice' }) },
];
const isTracker = computed(() => props.source.id !== 'errors');
const places = computed(() => {
  const { id, connected, places: all } = props.source;
  if (all.length) return all.join(t(', '));
  if (id === 'linear' && connected) return t('All teams');
  return connected ? '' : t('Not connected');
});

const saving = useAction(async (body: { takes?: InboxTakes; label?: string }) => {
  emit('changed', await call('PUT /inbox-sources/{source}', { source: props.source.id, body, within: at(props.workspace) }));
}, { failed: t('Not saved.'), inline: true });

/** What was chosen while there was no label yet. It is saved with the label. */
const wanted = ref<InboxTakes>();
const typed = ref(props.source.label);
const field = ref<HTMLInputElement | null>(null);
watch(() => props.source.label, (label) => { typed.value = label; });
const takes = computed({
  get: () => wanted.value ?? props.source.takes,
  set: (to) => {
    saving.clearError();
    wanted.value = undefined;
    if (to === props.source.takes) return;
    if (!isTracker.value || to === 'off' || props.source.label) return void saving.run({ takes: to });
    wanted.value = to;
    field.value?.focus();
  },
});
async function saveLabel() {
  const label = typed.value.trim();
  if (label !== props.source.label && await saving.run({ label, takes: label ? wanted.value : undefined })) wanted.value = undefined;
}

const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
</script>

<template>
  <div class="row inbox-source" :class="{ 'row-stacks': source.connected }">
    <div class="row-main">
      <span class="row-title">{{ NAME[source.id] }}</span>
      <span v-if="places" class="row-help">{{ places }}</span>
      <label v-if="isTracker && source.connected" class="inbox-source__label">
        <span>Label</span>
        <input
          ref="field" v-model="typed" class="field" type="text" autocomplete="off" autocapitalize="off" spellcheck="false"
          :readonly="saving.busy()" :aria-invalid="!!saving.error.value" @change="saveLabel"
        >
      </label>
      <span v-if="saving.error.value" class="row-help inbox-source__wrong" role="alert">{{ saving.error.value }}</span>
      <span v-else-if="wanted" class="row-help">Enter the label of the issues.</span>
      <span v-if="source.problem" class="state state-warn">{{ fromServer(source.problem) }}</span>
      <span v-else-if="heldBy && source.takes === 'create'" class="row-help">{{ t('Asks first because of a rule of {0}', heldBy) }}</span>
    </div>
    <div class="row-end">
      <AppSegments v-if="source.connected" v-model="takes" :label="NAME[source.id]" :options="CHOICES" />
      <RouterLink v-else-if="isTracker" class="btn quiet" :to="`/settings?tab=${source.id}`" :aria-current="undefined" :aria-label="t('Connect {0}', TRACKER[source.id as IssueTracker])">Connect</RouterLink>
      <button v-else type="button" class="btn quiet" aria-label="Connect a source of errors" @click="opening.run(`${SHIPPING}?tab=errors`, workspace.id)">Connect</button>
    </div>
  </div>
</template>

<style scoped>
/* The choice stands beside the name, above what else there is to say. */
.inbox-source {
  align-items: flex-start;
}
.inbox-source > .row-end {
  margin-top: 3px;
}
.inbox-source__label {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
  color: var(--ink-3);
}
.inbox-source__label .field {
  flex: 1;
  min-width: 0;
  max-width: 220px;
}
.inbox-source__label .field[aria-invalid='true'] {
  border-color: var(--err);
}
.inbox-source__wrong {
  color: var(--err-ink);
}
</style>
