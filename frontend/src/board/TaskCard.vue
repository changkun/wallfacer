<script setup lang="ts">
// One task on the board, as a card or as a line of a list. The title is a link to the open task
// and covers all of it, so a press anywhere opens it; what else can be pressed lies above it.
// A line has room for only some of the notes, so nothing in them can be pressed there: what is
// cut off would still get the focus. The menu and the open task have the same.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { standingOf } from '../preview/previews';
import { TASK_ACTIONS } from '../task/actions';
import NoteLine from '../task/NoteLine.vue';
import TaskNotes from '../task/TaskNotes.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import ChangeSize from '../ui/ChangeSize.vue';
import LogoMark from '../ui/LogoMark.vue';
import MarkedText from '../ui/MarkedText.vue';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { useTaskCard, type TaskCardProps } from './taskCard';

const props = defineProps<TaskCardProps>();
const { board, actions, name, naming, status, marked, notes, late, reporter, app, live, model, excerpt, tags, project, spec, size, age, spent, exceeded, over, main, menu, onKeydown, fresh } = useTaskCard(props);
const hasFacts = computed(() => !!(project.value || tags.value.length || spec.value || reporter.value || size.value || spent.value || exceeded.value.length || (!marked.value && age.value)));
</script>

<template>
  <article
    class="task-card" :class="[`task-card--${status.glyph}`, { 'task-card--row': row, 'task-card--unmarked': !marked, 'task-card--fresh': fresh, 'task-card--over': over }]"
    :data-task="task.id" :data-keeps-focus="task.id" @keydown="onKeydown"
  >
    <div v-if="marked" class="task-card__state">
      <StateGlyph :glyph="status.glyph" :label="status.label" />
      <span v-if="live" class="task-card__live">{{ live }}</span>
      <time v-else-if="age" class="task-card__age" :title="age.title">{{ age.text }}</time>
    </div>
    <RouterLink class="task-card__link" :to="taskLink(task.id)" :title="name" draggable="false" data-card-link>
      <span v-if="naming" class="task-card__naming"><AppIcon name="spinner" :size="12" /> Finding a title…</span>
      <MarkedText v-else :text="name" :words="board.asked.words" />
    </RouterLink>
    <span class="task-card__corner">
      <LogoMark v-if="model" :name="model.logo" :label="model.name" :size="15" />
      <AppMenu
        v-if="menu.length" :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="actions.busy(task)"
        @select="actions.run(task, $event)"
      />
    </span>

    <span v-if="!marked && live" class="task-card__live">{{ live }}</span>
    <TaskNotes v-if="notes.length || late || app" class="task-card__notes" :notes="notes">
      <NoteLine v-if="app" :tone="app.phase === 'ended' ? 'warn' : 'neutral'"><component :is="row ? 'span' : RouterLink" :class="!row && 'reach task-card__inline task-card__inline--quiet'" :to="row ? undefined : taskLink(task.id, 'preview')">Preview: {{ standingOf(app).toLowerCase() }}</component></NoteLine>
      <NoteLine v-if="late" tone="neutral">
        {{ plural(late, 'commit') }} behind
        <button v-if="!row" type="button" class="reach task-card__inline" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')">Sync</button>
      </NoteLine>
    </TaskNotes>
    <p v-if="excerpt" class="task-card__excerpt" :class="{ 'task-card__excerpt--err': task.status === 'failed' }">
      <MarkedText :text="excerpt.slice(0, 400)" :words="board.asked.words" />
    </p>

    <div v-if="hasFacts || main" class="task-card__foot">
      <div v-if="hasFacts" class="task-card__facts">
        <span v-if="project" class="task-card__named" :title="`Project ${project}`"><MarkTile :name="project" :size="14" /> {{ project }}</span>
        <button
          v-for="t in tags" :key="t.rawTag" type="button" class="task-card__tag" :class="t.tone && `task-card__tag--${t.tone}`"
          :title="`Show the tasks with the tag ${t.rawTag}`" @click="board.filterByTag(t.rawTag)"
        >{{ t.label }}</button>
        <span v-if="spec" class="task-card__named" title="The spec that it comes from"><AppIcon name="plan" :size="12" /> {{ spec }}</span>
        <span v-if="reporter" :title="reporter.title">from {{ reporter.name }}</span>
        <ChangeSize v-if="size" class="task-card__size" :added="size.added" :removed="size.removed" :files="size.files" />
        <span v-if="spent">{{ spent }}</span>
        <span v-for="p in exceeded" :key="p.of" class="task-card__over" title="Used of its budget">{{ p.text }}</span>
        <time v-if="!marked && age" class="task-card__age" :title="age.title">{{ age.text }}</time>
      </div>
      <button
        v-if="main" type="button" class="btn reach task-card__step" :class="main === 'start' ? 'quiet task-card__step--icon' : 'ghost'"
        :title="TASK_ACTIONS[main].title" :aria-label="TASK_ACTIONS[main].label" :disabled="actions.busy(task)" @click="actions.run(task, main)"
      ><AppIcon v-if="main === 'start'" name="play" :size="14" /><template v-else>{{ TASK_ACTIONS[main].label }}</template></button>
    </div>
  </article>
</template>

<style scoped src="./card.css"></style>
