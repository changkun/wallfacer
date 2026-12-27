<script setup lang="ts">
// What a person writes for a task on the board of a team. How its agent works is up to
// whoever takes it.
import { computed, ref } from 'vue';
import type { BoardText } from '../api/types';
import { taskTexts } from '../task/readyTexts';
import TagField from '../task/TagField.vue';
import TaskPicker from '../task/TaskPicker.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { matches } from '../ui/shortcuts';
import type { TeamBoard } from './board';

const text = defineModel<BoardText>({ required: true });
const props = defineProps<{
  board: TeamBoard;
  /** The task that is changed, which cannot wait for itself. */
  taskId?: string;
}>();
const emit = defineEmits<{ submit: [] }>();

const others = computed(() => props.board.view.tasks.filter((t) => t.id !== props.taskId).map((t) => ({ id: t.id, name: t.title, status: t.status })));
const needed = computed(() => text.value.needs.map((id) => ({ id, name: others.value.find((t) => t.id === id)?.name ?? 'A task that is not on the board any more' })));

const field = ref<InstanceType<typeof MarkdownField> | null>(null);
defineExpose({ element: () => field.value?.element() });

function onKeydown(e: KeyboardEvent) {
  if (!matches('submit', e) || e.defaultPrevented) return;
  e.preventDefault();
  emit('submit');
}
</script>

<template>
  <div class="team-fields" @keydown="onKeydown">
    <MarkdownField ref="field" v-model="text.text" :rows="6" label="What is to be done" placeholder="Describe the task" :sources="[taskTexts]" />
    <label class="team-fields__cell">
      <span>Title</span>
      <input v-model="text.title" type="text" class="field" placeholder="The first line of the text" autocomplete="off">
    </label>
    <div class="team-fields__cell">
      <span>What a test should check</span>
      <MarkdownField v-model="text.criteria" :rows="2" small label="What a test should check" placeholder="All unit tests pass" />
    </div>
    <div class="team-fields__grid">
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
