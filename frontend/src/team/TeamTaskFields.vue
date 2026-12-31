<script setup lang="ts">
// What a person writes for a task on the board of a team. How its agent works is up to
// whoever takes it.
import { computed, ref } from 'vue';
import type { BoardText } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import { t } from '../i18n';
import { useMedia } from '../lib/useSize';
import { choicesOf } from '../projects/projects';
import OptionRows from '../task/OptionRows.vue';
import { useOptions } from '../task/options';
import { taskTexts } from '../task/readyTexts';
import RequirementsField from '../task/RequirementsField.vue';
import TagField from '../task/TagField.vue';
import TaskPicker from '../task/TaskPicker.vue';
import AppSelect from '../ui/AppSelect.vue';
import { isSubmit } from '../ui/shortcuts';
import TitleField from '../ui/TitleField.vue';
import { fileOn, type TeamBoard } from './board';
import { problemOf } from './form';

const text = defineModel<BoardText>({ required: true });
const onPhone = useMedia('(max-width: 720px)');
const props = defineProps<{
  board: TeamBoard;
  /** The task that is changed, which cannot wait for itself. */
  taskId?: string;
}>();
const emit = defineEmits<{ submit: [] }>();

const others = computed(() => props.board.view.tasks.filter((t) => t.id !== props.taskId).map((t) => ({ id: t.id, name: t.title, status: t.status })));
const needed = computed(() => text.value.needs.map((id) => ({ id, name: others.value.find((t) => t.id === id)?.name ?? t('Deleted task') })));
const options = useOptions(() => ({ tags: text.value.tags.length > 0, blockers: text.value.needs.length > 0, criteria: !!text.value.criteria }));

const field = ref<InstanceType<typeof FilesField> | null>(null);
defineExpose({ element: () => field.value?.element(), problem: computed(() => problemOf(text.value) || field.value?.problem || '') });

function add(what: string) { options.open[what as keyof typeof options.open] = true; }
function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  emit('submit');
}
</script>

<template>
  <div class="sheet" @keydown="onKeydown">
    <div class="sheet-write">
      <TitleField v-model="text.title" label="Title" />
      <FilesField
        ref="field" v-model="text.text" v-model:files="text.files" used :at="(file) => fileOn(board, file)" :keep="board.keep" :rows="onPhone ? 1 : 5" kind="task" label="Description" placeholder="Describe the task"
        :sources="[taskTexts]" :more="options.more" @attach="add"
      >
        <slot name="send" />
      </FilesField>
    </div>
    <slot name="error" />
    <OptionRows>
      <slot name="who" />
      <AppSelect v-if="board.projects.length > 1" v-model="text.project" :options="choicesOf(board.projects, text.project)" aria-label="Project" row />
      <RequirementsField v-if="options.shows('criteria')" v-model="text.criteria" v-model:open="options.open.criteria" />
      <TagField v-if="options.shows('tags')" v-model="text.tags" v-model:open="options.open.tags" />
      <TaskPicker v-if="options.shows('blockers')" v-model="text.needs" v-model:open="options.open.blockers" :chosen="needed" :tasks="others" />
    </OptionRows>
  </div>
</template>
