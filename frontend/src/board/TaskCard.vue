<script setup lang="ts">
// One task on the board, as a card or as a line of a list. A line has room for only some of the
// notes, so nothing in them can be pressed there: what is cut off would still get the focus. The
// menu and the open task have the same.
import { RouterLink } from 'vue-router';
import { plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { standingOf } from '../preview/previews';
import { TASK_ACTIONS } from '../task/actions';
import NoteLine from '../task/NoteLine.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import ChangeSize from '../ui/ChangeSize.vue';
import LogoMark from '../ui/LogoMark.vue';
import MarkedText from '../ui/MarkedText.vue';
import MarkTile from '../ui/MarkTile.vue';
import CardFrame from './CardFrame.vue';
import { isLong } from './step';
import { useTaskCard, type TaskCardProps } from './taskCard';

const props = defineProps<TaskCardProps>();
const { board, actions, name, naming, notes, late, reporter, app, live, model, excerpt, tags, origin, project, spec, size, age, spent, exceeded, main, menu, onKeydown, fresh } = useTaskCard(props);
</script>

<template>
  <CardFrame
    :to="taskLink(task.id)" :name="name" :status="task.status" :row="row" :in-column="inColumn" :live="live" :notes="notes" :age="age" :class="{ 'task-card--fresh': fresh }"
    :data-task="task.id" :data-keeps-focus="task.id" @keydown="onKeydown"
  >
    <span v-if="naming" class="task-card__naming"><AppIcon name="spinner" :size="12" /> Generating title…</span>
    <MarkedText v-else :text="name" :words="board.asked.words" />
    <template #corner>
      <LogoMark v-if="model" :name="model.logo" :label="model.name" :size="15" />
      <AppMenu
        v-if="menu.length" :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="actions.busy(task)"
        @select="actions.run(task, $event)"
      />
    </template>
    <template v-if="late || app" #notes>
      <NoteLine v-if="app" :tone="app.phase === 'ended' ? 'warn' : 'neutral'"><component :is="row ? 'span' : RouterLink" :class="!row && 'reach task-card__inline task-card__inline--quiet'" :to="row ? undefined : taskLink(task.id, 'preview')">Preview: {{ standingOf(app).toLowerCase() }}</component></NoteLine>
      <NoteLine v-if="late" tone="neutral">
        {{ plural(late, 'commit') }} behind
        <button v-if="!row" type="button" class="reach task-card__inline" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')">Sync</button>
      </NoteLine>
    </template>
    <template v-if="excerpt" #text>
      <p class="task-card__excerpt" :class="{ 'task-card__excerpt--err': task.status === 'failed' }"><MarkedText :text="excerpt.slice(0, 400)" :words="board.asked.words" /></p>
    </template>
    <template #facts>
      <component
        :is="origin.url ? 'a' : 'span'" v-if="origin" class="task-card__origin" :href="origin.url || undefined" :target="origin.url ? '_blank' : undefined"
        :rel="origin.url ? 'noopener' : undefined" :title="origin.title"
      >{{ origin.name }}</component>
      <span v-if="project" class="task-card__named" :title="`Project ${project}`"><MarkTile :name="project" :size="14" /> {{ project }}</span>
      <button
        v-for="t in tags" :key="t.rawTag" type="button" class="task-card__tag" :class="t.tone && `task-card__tag--${t.tone}`"
        :title="`Filter by ${t.rawTag}`" @click="board.filterByTag(t.rawTag)"
      >{{ t.label }}</button>
      <span v-if="spec" class="task-card__named" title="Spec"><AppIcon name="plan" :size="12" /> {{ spec }}</span>
      <span v-if="reporter" :title="reporter.title">from {{ reporter.name }}</span>
      <span v-if="spent">{{ spent }}</span>
      <span v-for="p in exceeded" :key="p.of" class="task-card__over" title="Over budget">{{ p.text }}</span>
    </template>
    <template v-if="size" #size><ChangeSize :added="size.added" :removed="size.removed" :files="size.files" :short="!row" /></template>
    <template v-if="main" #steps>
      <button
        type="button" class="btn reach task-card__step" :class="main.id === 'start' ? 'quiet task-card__step--icon' : ['ghost', { 'task-card__step--long': isLong(main.label) }]"
        :title="main.id === 'start' ? main.label : main.title" :aria-label="main.label" :disabled="actions.busy(task)" @click="actions.run(task, main.id)"
      ><AppIcon v-if="main.id === 'start'" :name="main.icon" :size="14" /><template v-else>{{ main.label }}</template></button>
    </template>
  </CardFrame>
</template>

<style scoped src="./card.css"></style>
