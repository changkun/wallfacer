<script setup lang="ts" generic="K extends string">
// A page of many parts: their names at its side, in groups, and the open one beside them.
// Where the page is narrow they take turns: the names first, and the part that is chosen with a
// way back to them. What the caller listens to or sets as an attribute goes to the part that
// scrolls.
import { computed, ref, watch } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import AppIcon from './AppIcon.vue';
import { useOneThing, wayBack } from './bar';
import InBar from './InBar.vue';
import MarkTile from './MarkTile.vue';
import { vSideList } from './sideList';
import { NARROW as NARROW_WINDOW, useMedia, useSize } from '../lib/useSize';

const props = defineProps<{
  /** The name of the list. */
  label: string;
  /** The address of the page itself, where a narrow one has the names. */
  home: RouteLocationRaw;
  groups: readonly {
    name: string;
    /** The name that a person gave what the group is about, for its mark. */
    mark?: string;
    entries: readonly { id: K; label: string; to: RouteLocationRaw; /** A word after the name, in grey. */ note?: string }[];
    /** Makes one more: what the control beside the name of the group is called, and where it leads. */
    add?: { id: K; label: string; to: RouteLocationRaw };
  }[];
  open: K;
  /** The address names the open part. Without it that is the first one, beside the names. */
  chosen: boolean;
}>();
defineOptions({ inheritAttrs: false });
defineSlots<{
  /** narrow: the names are not beside it. listed: they stand in its place, and it is not seen. */
  default: (at: { narrow: boolean; listed: boolean }) => unknown;
  /** Stands in place of the names while they are not known. */
  instead?: () => unknown;
}>();

const reader = ref<HTMLElement | null>(null);
defineExpose({ reader });

// Another part begins at its top, however far the last one was read.
watch(() => props.open, () => reader.value?.scrollTo?.({ top: 0 }), { flush: 'post' });

/** Beside the names, the open part would be narrower than on a phone. */
const NARROW = 620;
const root = ref<HTMLElement | null>(null);
const size = useSize(root);
const narrow = computed(() => size.width > 0 && size.width <= NARROW);
const listed = computed(() => narrow.value && !props.chosen);
/** A narrow window has the way back in its bar by itself, and so has what a part has opened in its own place, which leads to that part first. */
const inNarrowWindow = useMedia(NARROW_WINDOW);
const hasOwn = computed(() => inNarrowWindow.value || !!wayBack.value?.over);
useOneThing(() => (narrow.value && props.chosen ? { label: props.label, to: props.home } : undefined));
const isOpen = (id: K) => !listed.value && id === props.open;
</script>

<template>
  <InBar v-if="narrow && chosen && !hasOwn" place="beside">
    <RouterLink class="btn quiet" :to="home" :aria-label="label"><AppIcon name="chevron-left" :size="14" /> All</RouterLink>
  </InBar>
  <div ref="root" class="page-list under-bar" :class="{ 'page-list--listed': listed }">
    <nav v-if="!narrow || listed" v-side-list="!listed" class="page-list__names" :class="{ 'side-list': !listed }" :aria-label="label">
      <slot name="instead">
        <section v-for="(g, i) in groups" :key="i" :aria-label="g.name">
          <h2 class="page-list__group">
            <MarkTile v-if="g.mark" :name="g.mark" :size="16" /><span>{{ g.name }}</span><RouterLink
              v-if="g.add" class="icon-btn sm" :class="{ on: isOpen(g.add.id) }" :to="g.add.to" :aria-label="g.add.label" :title="g.add.label"
            ><AppIcon name="add" :size="13" /></RouterLink>
          </h2>
          <RouterLink
            v-for="e in g.entries" :key="e.id" :to="e.to" class="page-list__name" :class="{ on: isOpen(e.id) }"
            :aria-current="isOpen(e.id) ? 'page' : undefined"
          ><span>{{ e.label }}</span><small v-if="e.note">{{ e.note }}</small><AppIcon v-if="listed" class="page-list__mark" name="chevron-right" :size="14" /></RouterLink>
        </section>
      </slot>
    </nav>

    <!-- Hidden and not taken away: what is typed in it is still there when it is opened again. -->
    <div v-show="!listed" ref="reader" class="page-list__open" tabindex="-1" v-bind="$attrs">
      <slot :narrow="narrow" :listed="listed" />
    </div>
  </div>
</template>

<style scoped>
.page-list {
  flex: 1;
  min-height: 0;
  display: flex;
  background: var(--bg);
}
.page-list__names {
  width: 220px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding: 0 8px 24px;
}
.page-list__group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--h-control);
  margin: 0;
  padding: 0 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
  font-weight: 400;
}
.page-list__group > span:last-of-type {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.page-list__group > a {
  margin-right: -6px;
}
.page-list__names section + section {
  margin-top: 16px;
}
.page-list__name {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--h-control);
  padding: 0 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  line-height: 1.4;
  color: var(--ink);
  text-decoration: none;
}
.page-list__name > span {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.page-list__name > small {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.page-list__name + .page-list__name {
  margin-top: 2px;
}
.page-list__name:hover {
  background: var(--bg-hover);
}
.page-list__name.on {
  background: var(--bg-active);
}
.page-list__open {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  outline: none;
  container-type: inline-size;
  padding-top: var(--under-bar);
  scroll-padding: var(--under-bar) 0 var(--foot-room);
  padding-bottom: var(--foot-room);
}
/* The names alone: the whole width, and rows for a finger. Those of a group lie on one piece, with a
   line between two of them, as the settings themselves do. */
.page-list--listed > .page-list__names {
  flex: 1;
  width: auto;
  padding: calc(4px + var(--under-bar)) var(--phone-side) calc(12px + var(--foot-room));
}
.page-list--listed :is(.page-list__group, .page-list__name) {
  padding-inline: var(--phone-side);
}
.page-list--listed .page-list__name {
  --round: var(--r-xl);
  min-height: calc(var(--h-control) + 4px);
  margin-top: 0;
  border-radius: 0;
  background: linear-gradient(var(--rule), var(--rule)) right / calc(100% - var(--phone-side)) 1px no-repeat var(--bg-group);
  background-position-y: 0;
}
.page-list--listed .page-list__name:first-of-type {
  border-start-start-radius: var(--round);
  border-start-end-radius: var(--round);
  background: var(--bg-group);
}
.page-list--listed .page-list__name:last-of-type {
  border-end-start-radius: var(--round);
  border-end-end-radius: var(--round);
}
.page-list--listed .page-list__name:active {
  background-color: var(--bg-active);
}
.page-list__mark {
  flex: none;
  color: var(--ink-4);
}
</style>
