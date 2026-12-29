<script setup lang="ts" generic="K extends string">
// A page of many parts: their names at its side, in groups, and the open one beside them.
// Where the page is narrow they take turns: the names first, and the part that is chosen with a
// way back to them. What the caller listens to or sets as an attribute goes to the part that
// scrolls.
import { computed, ref, watch } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import AppIcon from './AppIcon.vue';
import { useOneThing } from './bar';
import InBar from './InBar.vue';
import MarkTile from './MarkTile.vue';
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
/** A narrow window has the way back in its bar by itself. */
const inNarrowWindow = useMedia(NARROW_WINDOW);
useOneThing(() => (narrow.value && props.chosen ? { label: props.label, to: props.home } : undefined));
const isOpen = (id: K) => !listed.value && id === props.open;
</script>

<template>
  <InBar v-if="narrow && chosen && !inNarrowWindow" place="beside">
    <RouterLink class="btn quiet" :to="home" :aria-label="label"><AppIcon name="chevron-left" :size="14" /> All</RouterLink>
  </InBar>
  <div ref="root" class="page-list under-bar" :class="{ 'page-list--listed': listed }">
    <nav v-if="!narrow || listed" class="page-list__names" :aria-label="label">
      <slot name="instead">
        <section v-for="(g, i) in groups" :key="i" :aria-label="g.name">
          <h2 class="eyebrow page-list__group">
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
  flex: none;
  box-sizing: border-box;
  width: 220px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding: calc(12px + var(--under-bar)) 8px 24px;
  background: var(--bg-sunk);
  border-right: 1px solid var(--rule);
}
.page-list__names h2 {
  margin: 0;
  padding: 8px 10px 4px;
}
.page-list__group {
  display: flex;
  align-items: center;
  gap: 6px;
}
.page-list__group > span:last-of-type {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
/* No higher than the words beside it. */
.page-list__group > a {
  margin: -5px -6px -5px 0;
}
.page-list__names section + section {
  margin-top: 10px;
}
.page-list__name {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 5px 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  line-height: 1.4;
  color: var(--ink-2);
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
.page-list__name:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.page-list__name.on {
  background: var(--bg-active);
  color: var(--ink);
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
/* The names alone: the whole width, and rows for a finger. */
.page-list--listed > .page-list__names {
  flex: 1;
  width: auto;
  padding: calc(4px + var(--under-bar)) 6px calc(12px + var(--foot-room));
  background: none;
  border: none;
}
.page-list--listed .page-list__name {
  align-items: center;
  min-height: 44px;
  padding-block: 0;
  color: var(--ink);
}
.page-list__mark {
  flex: none;
  color: var(--ink-4);
}
</style>
