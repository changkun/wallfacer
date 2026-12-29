<script setup lang="ts">
// A routine in the list: what it is called, what its last run brought, when it runs, and
// whether it does. A press anywhere else on the row opens it.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { useTaskStore } from '../stores/tasks';
import { useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { besideControls } from '../ui/besideControls';
import { broughtBy, lastRun, useRoutineActions, whenText } from './schedule';

const props = defineProps<{
  routine: Task;
  /** Of its own, or '' for the one that new tasks have. */
  workflow: string;
}>();
const emit = defineEmits<{ open: [] }>();

const now = useNow();
const tasks = useTaskStore();
const rules = useRulesStore();
const projects = useProjectsStore();
const schedule = useRoutineActions();
const actions = useTaskActions();
const name = computed(() => taskName(props.routine));
const last = computed(() => broughtBy(tasks.tasks, props.routine));
const when = computed(() => whenText(props.routine, now.value, rules.against('autoimplement')));
const belongs = computed(() => [props.workflow, projects.nameOf(props.routine.project)].filter(Boolean).join(' · '));
const busy = computed(() => schedule.busy(props.routine) || actions.busy(props.routine));

const press = besideControls(() => emit('open'));
// Its switch pauses it, and a press opens it.
const menu = computed(() => actions.menu(props.routine, ['run-now', 'delete']));
</script>

<template>
  <li class="row clickable" @click="press">
    <div class="routine">
      <span class="routine__title">
        <button type="button" class="routine__name" :title="routine.prompt" @click="emit('open')">{{ name }}</button>
        <span v-if="belongs" class="routine__belongs">{{ belongs }}</span>
      </span>
      <span class="routine__last" :title="lastRun(routine, now)">
        <RouterLink v-if="last" class="reach" :to="taskLink(last.task.id)"><StateGlyph :glyph="TASK_STATUS[last.task.status].glyph" label="" :size="13" /> {{ last.words }}</RouterLink>
        <template v-else>{{ lastRun(routine, now) }}</template>
      </span>
      <span class="routine__when" :title="dateTime(routine.routine_next_run, now) || when">{{ when }}</span>
    </div>
    <AppSwitch :on="!!routine.routine_enabled" :label="`Runs “${name}” on schedule`" hide-label :busy="busy" @change="schedule.schedule(routine, { enabled: $event })" />
    <AppMenu :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="busy" @select="actions.run(routine, $event)" />
  </li>
</template>

<style scoped>
.routine {
  flex: 1;
  display: flex;
  align-items: baseline;
  gap: 1px 16px;
  min-width: 0;
  padding-block: 4px;
}
.routine > * {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.routine > .routine__title {
  flex: 1 1 200px;
  display: flex;
  align-items: baseline;
  gap: 10px;
}
.routine > .routine__last {
  flex: 0 0 150px;
  overflow: visible;
}
.routine > .routine__when {
  flex: 0 1 280px;
}
.routine__name,
.routine__belongs {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.routine__name {
  flex-shrink: 0;
  max-width: 100%;
  color: var(--ink);
  font-size: var(--fs-base);
  text-align: left;
}
.routine__last > a {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-2);
  text-decoration: underline var(--ink-4);
  text-underline-offset: 3px;
}
.routine__last > a:hover {
  text-decoration-color: currentColor;
}
@media (max-width: 720px) {
  .routine {
    flex-wrap: wrap;
  }
  .routine > .routine__title {
    flex-basis: 100%;
  }
  .routine > .routine__last {
    flex: none;
  }
  /* The name is right above, so the link takes a press from its own line to the end of the row. */
  .routine__last > a::after {
    top: 0;
    height: calc(100% + 7px);
    transform: translateX(-50%);
  }
  .routine > .routine__when {
    flex: 0 1 auto;
  }
}
</style>
