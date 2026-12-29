<script setup lang="ts">
// One version on the line of releases. A press shows what came with it, what its tag started
// on GitHub, and the hooks that have run after it here.
import { computed, ref, watch } from 'vue';
import type { HookRun, RecordOnly, WorkflowRun } from '../api/types.gen';
import { date, dateTime, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import { besideControls } from '../ui/besideControls';
import LogoMark from '../ui/LogoMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import ChangeList from './ChangeList.vue';
import { GLYPH_OF, hooksFact, runsFact, worst, type Repository } from './facts';
import KindBar from './KindBar.vue';
import type { HueOfKind } from './kinds';
import ReleaseHooks from './ReleaseHooks.vue';
import TagRuns from './TagRuns.vue';

const props = defineProps<{ release: Repository['releases'][number]; repository: Repository; /** What is looked for in all of them. */ only: RecordOnly | ''; runs: WorkflowRun[]; hooks: HookRun[]; hueOf: HueOfKind; /** Of the largest release. */ share: number }>();
defineEmits<{ /** A hook runs again. */ again: [] }>();
const now = useNow();
const open = ref(!!props.only);
watch(() => props.only, (only) => { open.value = !!only; });
const toggle = () => { open.value = !open.value; };
const press = besideControls(toggle);
const started = computed(() => worst(hooksFact(props.hooks), runsFact(props.runs)));
</script>

<template>
  <li class="release" :class="{ 'release--open': open }">
    <div class="release__line" @click="press">
      <span class="release__mark"><AppIcon name="tag" :size="14" /></span>
      <button type="button" class="release__tag" :aria-expanded="open" @click="toggle">{{ release.tag }}</button>
      <StateGlyph v-if="started" :glyph="GLYPH_OF[started.dot]" :label="started.text" />
      <span class="release__size">{{ release.tasks ? plural(release.tasks, 'task') : plural(release.commits, 'commit') }}<template v-if="release.automatic">, automatic</template></span>
      <KindBar class="release__kinds" :kinds="release.kinds" :hue-of="hueOf" :share="share" />
      <a v-if="release.url" class="icon-btn sm release__host" :href="release.url" target="_blank" rel="noopener" :aria-label="`${release.tag} on GitHub`"><LogoMark name="github" plain :size="15" /></a>
      <time class="release__when" :title="dateTime(release.at, now)">{{ date(release.at, now) }}</time>
      <AppIcon class="release__arrow" name="chevron-down" :size="14" />
    </div>
    <div v-if="open" class="release__below">
      <TagRuns v-if="runs.length" :runs="runs" />
      <ReleaseHooks v-if="hooks.length" :runs="hooks" @again="$emit('again')" />
      <ChangeList :folder="repository.folder" :url="repository.url" :release="release.tag" :only="only" :lines="Math.min(release.commits, 4)" />
    </div>
  </li>
</template>

<style scoped>
/* Its parts are the columns of the list. */
.release {
  position: relative;
  display: grid;
  grid-template-columns: subgrid;
  grid-column: 1 / -1;
}
/* The line of time, from mark to mark. */
.release:not(:last-child)::before {
  content: '';
  position: absolute;
  top: 34px;
  bottom: -10px;
  left: 13px;
  width: 1px;
  background: var(--rule-2);
}
.release__line {
  display: grid;
  grid-template-columns: subgrid;
  grid-column: 1 / -1;
  align-items: center;
  min-height: 44px;
  margin: 0 -10px;
  padding: 0 10px;
  border-radius: var(--r-sm);
  cursor: pointer;
  transition: background-color var(--dur-hover);
}
.release:not(.release--open) > .release__line:hover {
  background: var(--bg-hover);
}
.release__mark {
  z-index: 1;
  display: grid;
  place-items: center;
  width: 27px;
  height: 27px;
  border-radius: var(--r-sm);
  background: var(--hue-1);
  color: var(--hue-fg);
}
/* Those before the newest are history. */
.release + .release .release__mark {
  background: color-mix(in srgb, var(--hue-1) 18%, var(--bg));
  color: var(--hue-1);
}
.release__tag {
  justify-self: start;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.release__size {
  grid-column: 4;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  white-space: nowrap;
}
.release__kinds {
  grid-column: 5;
  max-width: 260px;
}
.release__host {
  grid-column: 6;
}
.release__when {
  grid-column: 7;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}
.release__arrow {
  grid-column: 8;
  color: var(--ink-3);
  transition: transform var(--dur-hover);
}
.release--open > .release__line > .release__arrow {
  transform: rotate(180deg);
}
.release__below {
  grid-column: 1 / -1;
  min-width: 0;
  padding: 0 0 12px 37px;
}
@media (max-width: 600px) {
  .release__line {
    padding: 8px 10px;
  }
  .release__size {
    grid-row: 2;
    grid-column: 2 / 5;
  }
  .release__kinds {
    display: none;
  }
  .release__host {
    grid-column: 5;
  }
  .release__when {
    grid-column: 6;
  }
  .release__arrow {
    grid-column: 7;
  }
}
</style>
