<script setup lang="ts">
// Has a workflow or an agent work on something at once. It becomes a task like any other.
import { computed, ref } from 'vue';
import { fileSource } from '../chat/mentions';
import { t } from '../i18n';
import { PHONE, useMedia } from '../lib/useSize';
import { inProject, useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { isSubmit } from '../ui/shortcuts';
import SubmitButton from '../ui/SubmitButton.vue';

const props = defineProps<{ workflow: string; name: string }>();
const emit = defineEmits<{ close: []; started: [task: string] }>();

const projects = useProjectsStore();
const tasks = useTaskStore();
const phone = useMedia(PHONE);
const text = ref('');
const field = ref<InstanceType<typeof MarkdownField> | null>(null);

const making = useAction(async () => {
  const made = await call('POST /tasks', { body: { prompt: text.value.trim(), flow: props.workflow, ...inProject(projects.forNew), start: true } });
  tasks.put(made);
  emit('started', made.id);
}, { failed: t('The task was not started.'), inline: true });
const idle = computed(() => !text.value.trim() || making.busy());
async function start() {
  if (text.value.trim()) await making.run();
}
function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  void start();
}
</script>

<template>
  <AppDialog open :title="t('Try “{0}”', name)" :initial-focus="() => field?.element()" @close="emit('close')">
    <AtFoot v-slot="{ there }">
      <p v-if="there" class="try__error" role="alert">{{ making.error.value }}</p>
      <MarkdownField ref="field" v-model="text" :bare="there" :rows="there ? 3 : 5" kind="trial" label="Task" placeholder="Describe the task" :sources="[fileSource]" @keydown="onKeydown">
        <SubmitButton v-if="there" :disabled="idle" @click="start">{{ making.busy() ? t('Starting…') : t('Start') }}</SubmitButton>
      </MarkdownField>
    </AtFoot>
    <template v-if="!phone" #foot>
      <p class="try__error" role="alert">{{ making.error.value }}</p>
      <SubmitButton :disabled="idle" @click="start">{{ making.busy() ? t('Starting…') : t('Start') }}</SubmitButton>
    </template>
  </AppDialog>
</template>

<style scoped>
.try__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
