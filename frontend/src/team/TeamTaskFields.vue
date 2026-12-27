<script setup lang="ts">
// What a person writes for a task on the board of a team. How its agent works is up to
// whoever takes it.
import { computed, ref } from 'vue';
import type { BoardText } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import { choicesOf } from '../projects/projects';
import { taskTexts } from '../task/readyTexts';
import TagField from '../task/TagField.vue';
import TaskPicker from '../task/TaskPicker.vue';
import AppSelect from '../ui/AppSelect.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { matches } from '../ui/shortcuts';
import { fileOn, type TeamBoard } from './board';
import { problemOf } from './form';

const text = defineModel<BoardText>({ required: true });
const props = defineProps<{
  board: TeamBoard;
  /** The task that is changed, which cannot wait for itself. */
  taskId?: string;
}>();
const emit = defineEmits<{ submit: [] }>();

const others = computed(() => props.board.view.tasks.filter((t) => t.id !== props.taskId).map((t) => ({ id: t.id, name: t.title, status: t.status })));
const needed = computed(() => text.value.needs.map((id) => ({ id, name: others.value.find((t) => t.id === id)?.name ?? 'A task that is not on the board any more' })));

const field = ref<InstanceType<typeof FilesField> | null>(null);
defineExpose({ element: () => field.value?.element(), problem: computed(() => problemOf(text.value) || field.value?.problem || '') });

function onKeydown(e: KeyboardEvent) {
  if (!matches('submit', e) || e.defaultPrevented) return;
  e.preventDefault();
  emit('submit');
}
</script>

<template>
  <div class="team-fields" @keydown="onKeydown">
    <FilesField ref="field" v-model="text.text" v-model:files="text.files" :at="(file) => fileOn(board, file)" :keep="board.keep" :rows="6" label="What is to be done" placeholder="Describe the task" :sources="[taskTexts]" />
    <label class="team-fields__cell">
      <span>Title</span>
      <input v-model="text.title" type="text" class="field" placeholder="The first line of the text" autocomplete="off">
    </label>
    <div class="team-fields__cell">
      <span>What a test should check</span>
      <MarkdownField v-model="text.criteria" :rows="2" small label="What a test should check" placeholder="All unit tests pass" />
    </div>
    <div class="team-fields__grid">
      <div v-if="board.projects.length > 1" class="team-fields__cell"><span>Project</span><AppSelect v-model="text.project" :options="choicesOf(board.projects, text.project)" aria-label="Project" block /></div>
      <div class="team-fields__cell"><span>Tags</span><TagField v-model="text.tags" /></div>
      <div class="team-fields__cell"><span>Waits for</span><TaskPicker v-model="text.needs" :chosen="needed" :tasks="others" /></div>
    </div>
  </div>
</template>

<style scoped>
.team-fields {
  /* Room for the ring around the first field. */
  padding-top: 3px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.team-fields__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
  gap: 14px 16px;
}
.team-fields__cell {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}
.team-fields__cell > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
</style>
