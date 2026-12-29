<script setup lang="ts">
// The wall: a brick for each task that has landed, the next ones at which agents work, those
// that hang above their place until the person has decided, and the person.
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import type { Task } from '../api/types';
import { ago, duration, instant, plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useSize } from '../lib/useSize';
import { taskName } from '../task/dependencies';
import { BRICK, GAP, lay, type Brick } from './lay';
import { atWorkOnWall, isAtWork, useWork } from './work';

/** So many courses are in sight below the one in which the person stands. */
const BELOW = 2;
const COURSE = BRICK + GAP;
/** Bricks fade out this near to the upper edge, so nothing that is to be read or pressed is there. */
const SKY = 52;
const OPEN_WIDTH = 72;
const NAME_WIDTH = 260;
/** At most so many places are taken by work that is not finished, so that their names have room. */
const MOST_OPEN = 6;

const router = useRouter();
const now = useNow();
const { landed, needs, atWork } = useWork();
const place = ref<HTMLElement | null>(null);
const size = useSize(place);

/** From 30px for a minute of work to 120px for an hour and a half. */
const widthOf = (ms: number) => Math.round(30 + 90 * Math.min(1, Math.log1p(ms / 60_000) / Math.log1p(90)));
const landedNow = computed(() => landed.data.value?.bricks ?? []);
const wall = computed(() => lay(landedNow.value.map((b) => widthOf(b.worked_ms)), size.width, Math.min(MOST_OPEN, needs.value.length + atWork.value.length), OPEN_WIDTH));
const ground = computed(() => size.height + Math.max(0, wall.value.person.course - BELOW) * COURSE);
const top = (course: number) => ground.value - (course + 1) * COURSE + GAP;

const bricks = computed(() => wall.value.bricks.map((b, i) => ({ ...b, task: landedNow.value[i] })).filter(({ course }) => top(course) < size.height && top(course) > -BRICK));

/** So wide are the bricks of the wall that is only drawn as an outline, while nothing has landed. */
const PLANNED = [96, 62, 118, 74, 54, 102, 84, 66, 110, 58, 90, 72, 120, 64, 98, 80, 56, 104];
const planned = computed(() => (landed.data.value && !landedNow.value.length ? lay(PLANNED, size.width, 0).bricks : []));

// A task that lands while the page is open falls into its place.
const fallen = ref(new Set<string>());
watch(landed.data, (now, before) => {
  const there = new Set(before?.bricks.map((b) => b.id));
  fallen.value = new Set(before ? now?.bricks.map((b) => b.id).filter((id) => !there.has(id)) : []);
});

const SAYS = { failed: 'failed', waits: 'waits for you', work: 'at work' };
const stateOf = (task: Task): keyof typeof SAYS => (isAtWork(task) ? 'work' : task.status === 'failed' ? 'failed' : 'waits');
/** What waits longest for the person is nearest to them. The name of what is at work goes on towards the middle, so there is one at each end of a course, and none in that of the person while there are others. */
const next = computed(() => {
  const { person } = wall.value;
  const open = wall.value.open.filter((b) => top(b.course) > SKY);
  const isLeft = (b: Brick) => b.x < person.x;
  const ends = open.filter((b, i) => open.findIndex((other) => other.course === b.course && isLeft(other) === isLeft(b)) === i);
  const forWork = [...ends.filter((b) => b.course !== person.course), ...ends.filter((b) => b.course === person.course)].slice(0, atWork.value.length);
  const put = (tasks: Task[], places: Brick[]) => tasks.slice(0, places.length).map((task, i) => ({ ...places[i], task, state: stateOf(task), name: taskName(task), isLeft: isLeft(places[i]) }));
  return [...put(needs.value, open.filter((b) => !forWork.includes(b))), ...put(atWork.value, forWork)];
});
watch(next, (list) => { atWorkOnWall.value = list.filter((b) => b.state === 'work').map((b) => b.task.id); }, { immediate: true });
onBeforeUnmount(() => { atWorkOnWall.value = []; });
const since = (task: Task) => (instant(task.updated_at) ? duration(Math.max(0, now.value - instant(task.started_at ?? task.updated_at))) : '');

const lately = computed(() => landed.data.value?.landed_lately ?? 0);
/** Nothing is ever above the person, since the wall grows towards them. */
const aboveThem = computed(() => ({ left: `${within(wall.value.person.x, 170)}px` }));
const over = ref<(typeof bricks.value)[number] | null>(null);
/** Where the middle of a text of this width is, so that it stays on the page. */
const within = (x: number, width: number) => Math.min(Math.max(x, width / 2 + 8), size.width - width / 2 - 8);
</script>

<template>
  <section ref="place" class="wall" aria-label="The wall">
    <template v-if="size.width">
      <svg class="wall__bricks" :width="size.width" :height="size.height" role="img" :aria-label="`${plural(lately, 'task')} landed in the last seven days`">
        <defs>
          <linearGradient id="wall-clay" gradientUnits="userSpaceOnUse" x1="0" x2="0" :y1="size.height * 0.2" :y2="size.height">
            <stop offset="0" class="wall__1" /><stop offset=".333" class="wall__2" /><stop offset=".667" class="wall__3" /><stop offset="1" class="wall__4" />
          </linearGradient>
        </defs>
        <rect v-for="b in planned" :key="`${b.course}-${b.x}`" class="wall__brick--planned" :x="b.x + 0.75" :y="top(b.course) + 0.75" :width="b.width - 1.5" :height="BRICK - 1.5" rx="6" />
        <rect
          v-for="b in bricks" :key="b.task.id" class="wall__brick" :class="{ 'wall__brick--falls': fallen.has(b.task.id) }" :x="b.x" :y="top(b.course)" :width="b.width" :height="BRICK" rx="6" fill="url(#wall-clay)"
          @pointerenter="over = b" @pointerleave="over = null" @click="router.push(taskLink(b.task.id))"
        />
      </svg>

      <span class="wall__person" :style="{ left: `${wall.person.x}px`, top: `${top(wall.person.course) + BRICK}px` }" aria-hidden="true" />

      <RouterLink
        v-for="b in next" :key="b.task.id" class="next" :class="[`next--${b.state}`, { 'next--right': !b.isLeft }]" :to="taskLink(b.task.id)" :title="b.state === 'work' ? undefined : b.name"
        :aria-label="`${b.name}, ${SAYS[b.state]}`" :style="{ left: `${b.x}px`, top: `${top(b.course)}px`, width: `${b.width}px` }"
      >
        <span class="next__place" />
        <span class="next__brick" /><span v-if="b.state === 'failed'" class="next__brick next__brick--half" />
        <span v-if="b.state === 'work'" class="next__name"><b>{{ b.name }}</b><span>{{ since(b.task) }}</span></span>
      </RouterLink>

      <p v-if="over" class="wall__over" :style="{ left: `${within(over.x + over.width / 2, NAME_WIDTH)}px`, top: `${top(over.course)}px` }" aria-hidden="true"><b>{{ over.task.title }}</b><span>{{ ago(over.task.landed_at, now) }}</span></p>
      <p v-if="landed.data.value && !landedNow.length" class="wall__count" :style="aboveThem">Every task that lands becomes a brick.</p>
      <p v-else-if="lately" class="wall__count" :style="aboveThem" aria-hidden="true"><b>{{ lately }}</b> {{ lately === 1 ? 'task' : 'tasks' }} landed in 7 days</p>
      <p v-if="landed.error.value" class="wall__failed" role="alert">What has landed could not be loaded. {{ landed.error.value }}</p>
    </template>
  </section>
</template>

<style scoped>
.wall {
  position: relative;
  flex: none;
  height: clamp(200px, 37vh, 340px);
  overflow: hidden;
  background: linear-gradient(var(--bg), color-mix(in srgb, var(--wall-1) 11%, var(--bg)));
}
/* What will be there: the outline of a wall. */
.wall__brick--planned {
  fill: none;
  stroke: url(#wall-clay);
  stroke-opacity: 0.34;
  stroke-dasharray: 5 4;
}
/* What rises above the page goes out of sight softly. */
.wall__bricks {
  display: block;
  mask-image: linear-gradient(transparent, black 52px);
}
.wall__1 { stop-color: var(--wall-1); }
.wall__2 { stop-color: var(--wall-2); }
.wall__3 { stop-color: var(--wall-3); }
.wall__4 { stop-color: var(--wall-4); }
.wall__brick {
  cursor: pointer;
}
.wall__brick:hover {
  filter: brightness(1.14);
}
.wall__brick--falls {
  animation: brick-falls 620ms cubic-bezier(0.5, 0, 0.9, 0.6) backwards;
}
.wall__person {
  position: absolute;
  width: 54px;
  height: 54px;
  margin: -54px 0 0 -27px;
  border-radius: 50%;
  background: linear-gradient(var(--person-1), var(--person-2));
  transition: left var(--dur-in) var(--ease-fluid), top var(--dur-in) var(--ease-fluid);
}

/* The next brick: its place, the brick, and the name of what is being built. */
.next {
  position: absolute;
  height: 24px;
}
.next:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: 3px;
  border-radius: var(--r-sm);
}
.next__place,
.next__brick {
  position: absolute;
  inset: 0;
  border-radius: var(--r-sm);
}
.next--work .next__place {
  border: 1.6px solid var(--wall-1);
  background: color-mix(in srgb, var(--wall-1) 14%, transparent);
}
/* How far an agent is nobody knows. That it works is seen. */
.next--work .next__brick {
  overflow: hidden;
}
.next--work .next__brick::before {
  content: "";
  position: absolute;
  inset: 0 auto 0 -45%;
  width: 45%;
  background: linear-gradient(90deg, transparent, var(--wall-1));
  animation: at-work 1.9s cubic-bezier(0.4, 0, 0.3, 1) infinite;
}
.next--waits .next__place {
  border: 1.6px dashed var(--gold);
}
.next--waits .next__brick {
  background: var(--gold);
  transform-origin: 50% -60px;
  animation: hangs 3.4s ease-in-out infinite alternate;
}
/* Two halves, with the crack between them. */
.next--failed .next__brick {
  background: var(--err);
  transform: rotate(-3deg);
  clip-path: polygon(0 0, 47% 0, 54% 38%, 44% 62%, 50% 100%, 0 100%);
}
.next--failed .next__brick--half {
  transform: translateX(3px) rotate(4deg);
  clip-path: polygon(50% 0, 100% 0, 100% 100%, 53% 100%, 47% 62%, 57% 38%);
}
.next__name,
.wall__over {
  position: absolute;
  display: flex;
  gap: 6px;
  max-width: 260px;
  margin: 0;
  padding: 4px 9px;
  overflow: hidden;
  border-radius: var(--r-sm);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
  font-size: var(--fs-sm);
  line-height: 18px;
  color: var(--ink-3);
  white-space: nowrap;
  transform: translate(-50%, calc(-100% - 7px));
}
/* It goes on towards the middle, where nothing is above the wall. */
.next__name {
  top: 0;
  left: 0;
  transform: translateY(calc(-100% - 7px));
}
.next--right .next__name {
  right: 0;
  left: auto;
}
.next__name b,
.wall__over b {
  overflow: hidden;
  text-overflow: ellipsis;
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.wall__over {
  z-index: 2;
  pointer-events: none;
}
.wall__count {
  position: absolute;
  top: 22px;
  margin: 0;
  color: var(--ink-3);
  text-align: center;
  white-space: nowrap;
  transform: translateX(-50%);
}
.wall__count b {
  display: block;
  font-size: 38px;
  line-height: 44px;
  font-weight: var(--fw-medium);
  letter-spacing: var(--ls-title);
  color: var(--ink);
}
.wall__failed {
  position: absolute;
  inset: 18px 28px auto;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
