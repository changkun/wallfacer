<script setup lang="ts">
// A routine in the list: what it is called, when it runs, what its last run brought, and
// whether it does. When it runs the next time is in the tooltip, and in the row where that is
// not to be expected of its switch. A press anywhere else on the row opens it.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { t } from '../i18n';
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
import { broughtBy, lastRun, timesText, useRoutineActions, whenText } from './schedule';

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
const idleBy = computed(() => rules.against('autoimplement'));
const next = computed(() => [whenText(props.routine, now.value, idleBy.value), dateTime(props.routine.routine_next_run, now.value)].filter(Boolean).join('\n'));
const when = computed(() => (idleBy.value && props.routine.routine_enabled ? `${timesText(props.routine)} · ${t('Manual only')}` : timesText(props.routine)));
const belongs = computed(() => [props.workflow, projects.nameOf(props.routine.project)].filter(Boolean).join(' · '));
const busy = computed(() => schedule.busy(props.routine) || actions.busy(props.routine));

const press = besideControls(() => emit('open'));
// Its switch pauses it, and a press opens it.
const menu = computed(() => actions.menu(props.routine, ['run-now', 'delete']));
</script>

<template>
  <li class="list-row routine" @click="press">
    <div class="routine__what">
      <button type="button" class="list-row__name" :title="routine.prompt" @click="emit('open')">{{ name }}</button>
      <span v-if="belongs" class="list-row__beside routine__belongs">{{ belongs }}</span>
      <span class="list-row__beside routine__when" :title="next">{{ when }}</span>
      <span class="routine__last" :title="lastRun(routine, now)">
        <RouterLink v-if="last" class="reach" :to="taskLink(last.task.id)"><StateGlyph :glyph="TASK_STATUS[last.task.status].glyph" label="" /> {{ last.words }}</RouterLink>
        <template v-else>{{ lastRun(routine, now) }}</template>
      </span>
    </div>
    <AppSwitch :on="!!routine.routine_enabled" :label="t('Runs “{0}” on schedule', name)" hide-label :busy="busy" @change="schedule.schedule(routine, { enabled: $event })" />
    <AppMenu :items="menu" :label="t('More for “{0}”', name)" button-class="icon-btn sm" :disabled="busy" @select="actions.run(routine, $event)" />
  </li>
</template>

<style scoped>
.routine {
  cursor: pointer;
}
.routine:hover {
  background: var(--bg-hover);
}
.routine__what {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 0 var(--gap-inline);
  min-width: 0;
}
.routine__last {
  flex: none;
  margin-left: auto;
  padding-right: 8px;
  color: var(--ink-3);
}
.routine__last > a {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink-3);
  text-decoration: none;
}
.routine__last > a:hover {
  color: var(--ink);
}
/* The name has the first line of the row, the rest the second one. */
@media (max-width: 720px) {
  .routine {
    padding-block: 6px;
  }
  .routine__what {
    flex-wrap: wrap;
  }
  .routine__what > .list-row__name {
    flex-basis: 100%;
  }
  .routine__what > .routine__last {
    order: 1;
    margin: 0;
    padding: 0;
  }
  .routine__what > .list-row__beside {
    flex: 0 1 auto;
    order: 2;
  }
  .routine__what > .routine__when {
    flex: 1 1 0;
  }
  .routine__what > :not(.list-row__name) {
    font-size: var(--fs-sm);
  }
  /* The name is right above, so the link takes a press from its own line to the end of the row. */
  .routine__last > a::after {
    top: 0;
    height: calc(100% + 9px);
    transform: translateX(-50%);
  }
}
</style>
