<script setup lang="ts">
// What a person writes for a task on the board of a team. How its agent works is up to
// whoever takes it.
import { computed, ref } from 'vue';
import type { BoardText } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import { firstLine } from '../lib/plainText';
import { PHONE, useMedia } from '../lib/useSize';
import { choicesOf } from '../projects/projects';
import OptionLine from '../task/OptionLine.vue';
import { useOptions } from '../task/options';
import { taskTexts } from '../task/readyTexts';
import RequirementsField from '../task/RequirementsField.vue';
import TagField from '../task/TagField.vue';
import TaskPicker from '../task/TaskPicker.vue';
import AtFoot from '../ui/AtFoot.vue';
import AppSelect from '../ui/AppSelect.vue';
import { isSubmit } from '../ui/shortcuts';
import TitleField from '../ui/TitleField.vue';
import { fileOn, type TeamBoard } from './board';
import { problemOf } from './form';

const text = defineModel<BoardText>({ required: true });
const props = defineProps<{
  board: TeamBoard;
  /** The task that is changed, which cannot wait for itself. */
  taskId?: string;
  /** On a phone the text is written at the foot of the window, with what is in the slot `send`. */
  atFoot?: boolean;
}>();
const phone = useMedia(PHONE);
const emit = defineEmits<{ submit: [] }>();

const others = computed(() => props.board.view.tasks.filter((t) => t.id !== props.taskId).map((t) => ({ id: t.id, name: t.title, status: t.status })));
const needed = computed(() => text.value.needs.map((id) => ({ id, name: others.value.find((t) => t.id === id)?.name ?? 'Deleted task' })));
const options = useOptions(() => ({ tags: text.value.tags.length > 0, blockers: text.value.needs.length > 0, criteria: !!text.value.criteria }));

const field = ref<InstanceType<typeof FilesField> | null>(null);
defineExpose({ element: () => field.value?.element(), problem: computed(() => problemOf(text.value) || field.value?.problem || '') });

function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  emit('submit');
}
</script>

<template>
  <div class="task-form" :class="{ 'task-form--foot': phone && atFoot }" @keydown="onKeydown">
    <TitleField v-model="text.title" label="Title" :placeholder="firstLine(text.text)" />
    <AtFoot v-slot="{ there }" :stays="!atFoot">
      <slot v-if="there" name="error" />
      <FilesField ref="field" v-model="text.text" v-model:files="text.files" bare quiet :at="(file) => fileOn(board, file)" :keep="board.keep" :rows="there ? 1 : 6" label="Description" placeholder="Describe the task" :sources="[taskTexts]">
        <template #default="{ resting }"><slot v-if="there && !resting" name="send" /></template>
      </FilesField>
    </AtFoot>
    <RequirementsField v-if="options.shows('criteria')" v-model="text.criteria" v-model:open="options.open.criteria" />
    <OptionLine :options="options">
      <slot name="who" />
      <AppSelect v-if="board.projects.length > 1" v-model="text.project" :options="choicesOf(board.projects, text.project)" aria-label="Project" title="Project" inline icon="folder" :usual="!text.project" />
      <TagField v-if="options.shows('tags')" v-model="text.tags" v-model:open="options.open.tags" />
      <TaskPicker v-if="options.shows('blockers')" v-model="text.needs" v-model:open="options.open.blockers" :chosen="needed" :tasks="others" />
    </OptionLine>
  </div>
</template>

<style scoped src="../task/task-form.css"></style>
