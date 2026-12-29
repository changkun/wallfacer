<script setup lang="ts">
// The history of a repository as the wall of the logo. Each release is a finished course, and a
// press on it opens the releases. On top is what is not released, in courses that still go up,
// and over their ends hang the pull requests and tasks that will come next.
import { computed } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import { count, date, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import PersonMark from '../ui/PersonMark.vue';
import { factOf, nameOf, pageOf, type Page, type Repository } from './facts';
import { brickOf, bricks, wallOf, type Brick } from './wall';

const props = defineProps<{ page: Page; repository: Repository; releasesAt: RouteLocationRaw }>();
const now = useNow();
const wall = computed(() => wallOf(props.repository));

const COLORS = ['var(--wall-1)', 'var(--wall-2)', 'var(--wall-3)', 'var(--wall-4)'];
/** The color between the sky, 0, and the ground, 1. */
function colorAt(height: number): string {
  const at = Math.min(height * 3, 2.999);
  return `color-mix(in oklab, ${COLORS[Math.floor(at) + 1]} ${Math.round((at % 1) * 100)}%, ${COLORS[Math.floor(at)]})`;
}
/** What is not released keeps the blue of the sky, and the rest goes down to the ground. */
const colors = (from: number, to: number) => ({ background: `linear-gradient(${colorAt(from)}, ${colorAt(to)})` });
const finished = computed(() => {
  const all = wall.value.finished.reduce((n, f) => n + f.courses, 0);
  let above = 0;
  return wall.value.finished.map(({ release, courses }) => ({
    release,
    courses: Array.from({ length: courses }, (_, i) => {
      const at = (n: number) => 0.24 + (0.76 * n) / all;
      above++;
      return { left: bricks(`${release.tag} ${i} left`, WIDE / 2), right: bricks(`${release.tag} ${i}`, WIDE), color: colors(at(above - 1), at(above)) };
    }),
  }));
});
/** Enough bricks for the widest window; those that have no room are not seen. */
const WIDE = 40;
const open = computed(() => wall.value.open.map((length, i, all) => ({
  length, bricks: bricks(`${props.repository.name} ${i}`, WIDE), color: colors(0.16 * (1 - (i + 1) / all.length), 0.16 * (1 - i / all.length)),
})));

const ORDER: Brick[] = ['waits', 'broken', 'made'];
/** The courses that go as far as the place where the person stands. */
const full = computed(() => wall.value.open.filter((length) => length > 0.98).length);
/** What comes next, each over the end of a course that is still open. */
const coming = computed(() => {
  const ends = wall.value.open.map((length, course) => ({ length, course })).filter((e) => e.length < 0.88);
  const works = [...props.page.coming, ...props.page.others].filter((w) => w.repository === props.repository.name)
    .map((work) => ({ work, brick: brickOf({ work, repository: props.repository }) }));
  return works.sort((a, b) => ORDER.indexOf(a.brick) - ORDER.indexOf(b.brick)).slice(0, ends.length).map(({ work, brick }, i) => ({
    brick, end: ends[i]!, to: pageOf(work, props.repository.folder), author: work.pull?.author, number: work.pull && `#${work.pull.number}`,
    name: `${nameOf(work)}: ${factOf(work, props.repository.branch).text}`,
  }));
});
</script>

<template>
  <section class="wall" aria-label="Releases and what comes next">
    <div class="wall__open">
      <div v-for="(course, i) in open" :key="i" class="wall__course" :style="{ width: `calc(${course.length * 100}% + 24px)` }">
        <i v-for="(width, b) in course.bricks" :key="b" :style="{ flexBasis: `${width}px`, ...course.color }" />
      </div>
      <component
        :is="c.to ? 'RouterLink' : 'span'" v-for="c in coming" :key="c.name" class="wall__coming" :class="`wall__coming--${c.brick}`" :to="c.to" :title="c.name" :aria-label="c.name"
        :style="{ left: `calc(${c.end.length * 100}% + 4px)`, bottom: `calc(${c.end.course} * var(--course))` }"
      >
        <span v-if="c.brick === 'made'" class="wall__maker"><PersonMark v-if="c.author" :name="c.author" :size="20" /><AppIcon v-else name="automation" :size="13" /></span>
        <span v-else class="wall__brick">{{ c.number }}</span>
      </component>
      <span class="wall__person" :style="{ bottom: open.length ? `calc(${full} * var(--course))` : '-5px' }" aria-hidden="true" />
    </div>
    <RouterLink
      v-for="{ release, courses } in finished" :key="release.tag" class="wall__release" :to="releasesAt"
      :aria-label="`${release.tag}, ${plural(release.commits, 'commit')}, ${date(release.at, now)}`" :title="`${count(release.commits)} commits, ${date(release.at, now)}`"
    >
      <div v-for="(course, i) in courses" :key="i" class="wall__row">
        <div class="wall__course wall__course--left"><i v-for="(width, b) in course.left" :key="b" :style="{ flexBasis: `${width}px`, ...course.color }" /></div>
        <div class="wall__course">
          <span v-if="!i" class="wall__name"><AppIcon name="tag" :size="12" />{{ release.tag }}</span>
          <i v-for="(width, b) in course.right" :key="b" :style="{ flexBasis: `${width}px`, ...course.color }" />
        </div>
      </div>
    </RouterLink>
  </section>
</template>

<style scoped>
/* It goes from edge to edge of the page, and its names begin where the text of the page does. */
.wall {
  --brick: 20px;
  --mortar: 4px;
  --next: 60px;
  --course: calc(var(--brick) + var(--mortar));
  --edge: calc((100% - min(100% - 2 * var(--page-side), var(--column))) / 2);
  overflow: hidden;
  margin: 0 calc(-1 * var(--page-side)) 26px;
  padding-top: 38px;
}
.wall__open {
  position: relative;
  display: flex;
  flex-direction: column-reverse;
  gap: var(--mortar);
  min-height: 50px;
}
/* As many bricks as there is room for; the others are in a second line, which is not seen. */
.wall__course {
  display: flex;
  flex-wrap: wrap;
  gap: var(--mortar);
  overflow: hidden;
  height: var(--brick);
}
.wall__open .wall__course {
  margin-left: -24px;
}
.wall i {
  flex: 1 0 auto;
  max-width: 100%;
  height: var(--brick);
  border-radius: var(--r-sm);
}
.wall__release {
  display: grid;
  gap: var(--mortar);
  margin-top: 9px;
  transition: filter var(--dur-hover);
}
.wall__release:hover {
  filter: brightness(1.07);
}
.wall__row {
  display: grid;
  grid-template-columns: var(--edge) minmax(0, 1fr);
}
.wall__course--left {
  flex-direction: row-reverse;
  margin-left: -20px;
  padding-right: var(--mortar);
}
.wall__row .wall__course:last-child {
  margin-right: -20px;
}
.wall__name {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: var(--brick);
  padding: 0 8px 0 6px;
  border-radius: var(--r-sm);
  background: var(--bg-card);
  box-shadow: inset 0 0 0 1px var(--rule);
  color: var(--ink);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
/* The place of a brick that comes next, and the brick over it. */
.wall__coming {
  position: absolute;
  box-sizing: border-box;
  width: var(--next);
  height: var(--brick);
  border: 1.5px dashed var(--gold);
  border-radius: var(--r-sm);
}
.wall__coming--broken {
  border-color: var(--err);
}
.wall__coming--made {
  border: 1.5px solid var(--wall-1);
  background: linear-gradient(90deg, var(--wall-1) 55%, transparent 55%);
}
.wall__brick {
  position: absolute;
  bottom: 30px;
  left: -2px;
  display: grid;
  place-items: center;
  box-sizing: border-box;
  width: var(--next);
  height: var(--brick);
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  rotate: -5deg;
  transition: bottom var(--dur-hover), rotate var(--dur-hover);
}
/* A press lets it down, and the pointer shows where. */
.wall__coming:hover .wall__brick {
  bottom: 12px;
  rotate: 0deg;
}
.wall__coming--broken .wall__brick {
  background: var(--err);
  color: var(--hue-fg);
  /* The crack is beside the number. */
  clip-path: polygon(0 0, 68% 0, 74% 36%, 66% 64%, 71% 100%, 0 100%, 0 0, 100% 0, 100% 100%, 78% 100%, 73% 64%, 81% 36%, 75% 0, 0 0);
  padding-right: 16px;
  rotate: 4deg;
}
.wall__maker {
  position: absolute;
  bottom: 22px;
  left: 20px;
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--ink);
  color: var(--bg);
}
.wall__person {
  position: absolute;
  right: 30px;
  width: 46px;
  height: 46px;
  border-radius: 50%;
  background: linear-gradient(var(--person-1), var(--person-2));
}
@media (max-width: 720px) {
  .wall {
    --next: 46px;
  }
  .wall__coming--broken .wall__brick {
    padding-right: 10px;
  }
  .wall__maker {
    left: 13px;
  }
  .wall__open {
    min-height: 0;
  }
  .wall__person {
    display: none;
  }
}
</style>
