<script setup lang="ts">
// Who does the work of a task: it goes from one agent to the next, and at the end to the person.
// Each has beside the name what it is at now. A line from left to right where there is room, and
// one below the other where there is none.
import { computed, ref } from 'vue';
import type { Agent, Flow, Task } from '../api/types';
import { taskLink } from '../lib/links';
import { useSize } from '../lib/useSize';
import { TASK_STATUS } from '../lib/labels';
import { taskName } from '../task/dependencies';
import { useWorkNow } from '../task/now';
import AppIcon from '../ui/AppIcon.vue';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import EndMark from './EndMark.vue';
import { markOf, type Mark } from './marks';
import { isAt, runsOf } from './usage';
import { agentOf, coordinationOf, legsOf, stagesOf, wayBack } from './workflow';

const props = defineProps<{ flow: Flow; agents: ReadonlyMap<string, Agent> }>();

/** An agent or the person, and what of the work is with them. */
interface Holder { id: string; name: string; mark?: Mark; back: string; tasks: Task[] }
interface Place { id: string; end?: 'task' | 'you'; holders: Holder[]; handedOut: boolean }

const { needs, atWork } = useWorkNow();
const places = computed((): Place[] => {
  const { flow, agents } = props;
  const [stages, how] = [stagesOf(flow.steps), coordinationOf(flow)];
  const end = (id: 'task' | 'you', name: string, tasks: Task[]): Place => ({ id: `:${id}`, end: id, holders: [{ id, name, back: '', tasks }], handedOut: false });
  const legs = legsOf(stages, how).map(({ steps, handedOut }): Place => ({
    id: steps[0].agent, handedOut,
    holders: steps.map((s) => ({
      id: s.agent, name: agentOf(s), mark: markOf(agents.get(s.agent), agentOf(s)), back: wayBack(s, stages, how),
      tasks: runsOf(atWork.value, flow.slug).filter((t) => isAt(t, s.agent)),
    })),
  }));
  return [end('task', 'Task', []), ...legs, end('you', 'You', runsOf(needs.value, flow.slug))];
});

const room = ref<HTMLElement | null>(null);
const size = useSize(room);
/** For a mark, a name of usual length and the arrow before it. */
const NARROWEST = 150;
const inLine = computed(() => size.width >= places.value.length * NARROWEST);
</script>

<template>
  <div ref="room">
    <ol class="relay" :class="{ 'relay--line': inLine }">
      <li v-for="(place, i) in places" :key="place.id" class="relay__place" :class="{ 'relay__place--task': place.end === 'task' }">
        <span v-if="i" class="relay__arrow" aria-hidden="true"><AppIcon name="forward" :size="14" /><AppIcon v-if="place.handedOut" name="back" :size="14" /></span>
        <ul class="relay__holders" :class="{ 'relay__holders--several': place.holders.length > 1, 'relay__holders--parts': place.handedOut }">
          <li v-for="h in place.holders" :key="h.id" class="relay__holder">
            <EndMark v-if="place.end" :of="place.end" /><MarkTile v-else v-bind="h.mark!" :size="24" />
            <span class="relay__name">{{ h.name }}</span>
            <span class="relay__now">
              <template v-if="h.tasks.length">
                <RouterLink class="relay__task reach" :to="taskLink(h.tasks[0].id)"><StateGlyph :glyph="TASK_STATUS[h.tasks[0].status].glyph" :label="TASK_STATUS[h.tasks[0].status].label" :size="13" /> <span>{{ taskName(h.tasks[0]) }}</span></RouterLink>
                <span v-if="h.tasks.length > 1" :title="h.tasks.slice(1).map(taskName).join('\n')">+{{ h.tasks.length - 1 }}</span>
              </template>
            </span>
            <span v-if="h.back" class="relay__back">{{ h.back }}</span>
          </li>
        </ul>
      </li>
    </ol>
  </div>
</template>

<style scoped>
.relay,
.relay__holders {
  margin: 0;
  padding: 0;
  list-style: none;
}
.relay__place {
  position: relative;
  min-width: 0;
}
.relay__arrow {
  display: none;
}
/* One below the other, a short line joins their marks. */
.relay:not(.relay--line) > .relay__place + .relay__place {
  --step: max(9px, var(--touch) - 24px); /* each has a link */
  margin-top: var(--step);
}
.relay:not(.relay--line) > .relay__place + .relay__place::before {
  content: '';
  position: absolute;
  top: calc(2px - var(--step));
  left: 11.5px;
  width: 1px;
  height: calc(var(--step) - 3px);
  background: var(--ink-4);
}
.relay__holder {
  display: grid;
  grid-template-columns: 24px fit-content(60%) minmax(0, 1fr);
  align-items: center;
  gap: 0 10px;
  min-width: 0;
}
.relay__name,
.relay__task > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.relay__name {
  font-weight: var(--fw-medium);
}
.relay__now {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
/* Above the link of the card around it. */
.relay__task {
  position: relative;
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  color: var(--ink-2);
  text-decoration: none;
}
.relay__task > span {
  text-decoration: underline var(--ink-4);
  text-underline-offset: 3px;
}
.relay__task:hover > span {
  text-decoration-color: currentColor;
}
.relay__back {
  grid-column: 2 / -1;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.35;
}
/* Those who have the work at the same time are beside each other, and below each other in a line. */
.relay__holders--several {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 16px;
}
.relay__holders--several > .relay__holder {
  flex: 1 1 130px;
}
.relay__holders--parts {
  margin-left: -5px;
  padding: 4px;
  border: 1px dashed var(--rule-2);
  border-radius: var(--r-lg);
}
:is(.relay--line, .relay__holders--several) .relay__holder {
  grid-template-columns: 24px minmax(0, 1fr);
}
:is(.relay--line, .relay__holders--several) .relay__now {
  grid-column: 2;
}

.relay--line {
  display: flex;
  align-items: flex-start;
}
.relay--line > .relay__place {
  flex: 1 1 0;
  display: flex;
  gap: 12px;
  max-width: 250px;
}
.relay--line > .relay__place + .relay__place {
  margin-left: 12px;
}
.relay--line > .relay__place--task {
  flex: none;
}
.relay--line .relay__arrow {
  flex: none;
  display: flex;
  flex-direction: column;
  justify-content: center;
  height: 24px;
  color: var(--ink-4);
}
.relay--line .relay__arrow > svg + svg {
  margin-top: -5px;
}
.relay--line .relay__holders {
  flex: 1;
  min-width: 0;
}
.relay--line .relay__holders--several {
  flex-direction: column;
}
.relay--line .relay__holders--several > .relay__holder {
  flex: none;
}
.relay--line .relay__holders--parts {
  margin: -5px 0 0;
}
/* The room is there before somebody works, so the card stays as high as it is. */
.relay--line .relay__now {
  min-height: 18px;
}
</style>
