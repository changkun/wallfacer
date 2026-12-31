<script setup lang="ts">
// One task on the board, as a card or as a line of a list. A line has room for only some of the
// notes, so nothing in them can be pressed there: what is cut off would still get the focus. The
// menu and the open task have the same. A phone has no menu on a card: it would lie below the round
// button at the foot, and the open task has all of it. The steps of a card there are those that the
// work of a project has for the same task.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import PullLink from '../landing/PullLink.vue';
import { MERGED } from '../lib/labels';
import { taskLink } from '../lib/links';
import { standingOf } from '../preview/previews';
import ProjectTile from '../projects/ProjectTile.vue';
import { TASK_ACTIONS } from '../task/actions';
import NoteLine from '../task/NoteLine.vue';
import { stateOf } from '../task/state';
import StepButton from '../task/StepButton.vue';
import { useSteps } from '../task/steps';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import ChangeSize from '../ui/ChangeSize.vue';
import LogoMark from '../ui/LogoMark.vue';
import MarkedText from '../ui/MarkedText.vue';
import CardFrame from './CardFrame.vue';
import { useTaskCard, type TaskCardProps } from './taskCard';

const props = defineProps<TaskCardProps>();
const { board, actions, name, naming, facts, late, reporter, app, live, pullsBeside, model, words, excerpt, tags, origin, project, spec, dated, waited, spent, main, menu, onKeydown, fresh } = useTaskCard(props);
const steps = useSteps(() => props.task);
/** The steps of a card on a phone. */
const stepsOnPhone = computed(() => (board.onPhone && !props.row ? steps.value : undefined));
</script>

<template>
  <CardFrame
    :to="taskLink(task.id)" :name="name" :status="task.status" :merged="stateOf(task) === MERGED" :row="row" :in-column="inColumn" :live="live" :notes="facts.notes" :dated="dated" :waited="waited"
    :wraps="board.large && !row" :words="words" :class="{ 'task-card--fresh': fresh }"
    :data-task="task.id" :data-keeps-focus="task.id" @keydown="onKeydown"
  >
    <span v-if="naming" class="task-card__naming"><AppIcon name="spinner" :size="12" /> Generating title…</span>
    <MarkedText v-else :text="name" :words="board.asked.words" />
    <template #corner>
      <AppMenu
        v-if="menu.length && !board.onPhone" :items="menu" :label="t('More for “{0}”', name)" button-class="icon-btn sm" :disabled="actions.busy(task)"
        @select="actions.run(task, $event)"
      />
      <LogoMark v-if="model" :name="model.logo" :label="model.name" :size="15" />
    </template>
    <template v-if="late || app || (pullsBeside && facts.pulls.length)" #notes>
      <template v-if="pullsBeside"><li v-for="pull in facts.pulls" :key="pull.id" class="task-card__pull"><PullLink :pull="pull" /></li></template>
      <NoteLine v-if="app" :tone="app.phase === 'ended' ? 'warn' : 'neutral'"><component :is="row ? 'span' : RouterLink" :class="!row && 'reach task-card__inline task-card__inline--quiet'" :to="row ? undefined : taskLink(task.id, 'preview')">Preview: {{ standingOf(app).toLowerCase() }}</component></NoteLine>
      <NoteLine v-if="late" tone="neutral">
        {{ tn(late, '{0} commit behind', '{0} commits behind') }}
        <button v-if="!row" type="button" class="reach task-card__inline" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')">Sync</button>
      </NoteLine>
    </template>
    <template v-if="excerpt" #text>
      <p class="task-card__excerpt" :class="{ 'task-card__excerpt--err': facts.words?.failed }"><MarkedText :text="excerpt.slice(0, 400)" :words="board.asked.words" /></p>
    </template>
    <template #facts>
      <span v-if="facts.proven" class="task-card__proven" :class="{ 'task-card__proven--open': facts.proven.shown < facts.proven.of }" title="Requirements checked"><AppIcon name="check" :size="12" /> {{ facts.proven.shown }} of {{ facts.proven.of }}</span>
      <span
        v-if="facts.budget" class="task-card__budget" :class="{ 'task-card__budget--over': facts.budget.share === 1 }" role="progressbar" aria-label="Budget"
        aria-valuemin="0" aria-valuemax="100" :aria-valuenow="Math.round(facts.budget.share * 100)" :title="t('Budget: {0}', facts.budget.text)"
      ><span :style="{ width: `${facts.budget.share * 100}%` }" /></span>
      <component
        :is="origin.url ? 'a' : 'span'" v-if="origin" class="task-card__origin" :href="origin.url || undefined" :target="origin.url ? '_blank' : undefined"
        :rel="origin.url ? 'noopener' : undefined" :title="origin.title"
      >{{ origin.name }}</component>
      <span v-if="project" class="task-card__named" :title="t('Project {0}', project)"><ProjectTile :project="{ id: task.project!, name: project }" :size="14" /> {{ project }}</span>
      <button
        v-for="tag in tags" :key="tag.rawTag" type="button" class="task-card__tag" :class="tag.tone && `task-card__tag--${tag.tone}`"
        :title="t('Filter by {0}', tag.rawTag)" @click="board.filterByTag(tag.rawTag)"
      >{{ tag.label }}</button>
      <span v-if="spec" class="task-card__named" title="Spec"><AppIcon name="plan" :size="12" /> {{ spec }}</span>
      <span v-if="reporter" :title="reporter.title">from {{ reporter.name }}</span>
      <span v-if="spent">{{ spent }}</span>
      <span v-if="facts.landed" class="task-card__landed" :title="facts.landed.title"><AppIcon v-if="facts.landed.branch" class="task-card__merged" name="merge" :size="12" /> <span>{{ facts.landed.text }}</span></span>
      <template v-if="!pullsBeside"><PullLink v-for="pull in facts.pulls" :key="pull.id" class="task-card__landed" :pull="pull" /></template>
    </template>
    <template v-if="facts.size" #size><ChangeSize :added="facts.size.added" :removed="facts.size.removed" :files="facts.size.files" :short="!row" /></template>
    <template v-if="stepsOnPhone ? stepsOnPhone.length : main" #steps>
      <template v-if="stepsOnPhone"><StepButton v-for="step in stepsOnPhone" :key="step.label" class="task-card__step" :step="step" /></template>
      <button
        v-else-if="main"
        type="button" class="reach task-card__step" :class="main.id === 'start' ? 'icon-btn sm task-card__step--icon' : ['btn quiet lead', { merges: main.merges }]"
        :title="main.id === 'start' ? main.label : main.title" :aria-label="main.label" :disabled="actions.busy(task)" @click="actions.run(task, main.id)"
      ><AppIcon v-if="main.id === 'start'" :name="main.icon" :size="14" /><template v-else>{{ main.label }}</template></button>
    </template>
  </CardFrame>
</template>

<style scoped src="./card.css"></style>
