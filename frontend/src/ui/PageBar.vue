<script setup lang="ts">
// The one bar over a page: the name of the page, what the page puts beside that and at the
// right (InBar), and in the default slot what is at hand on every page. In a narrow window it
// begins with the way back from the one thing that the page shows, and in every window with the
// one from what stands in the place of a list. A page without a way of its own has the arrows to
// the views before and after there, where the frame has none. Pages that are tabs of one entry have those in
// the place of the name (`name`). A tight bar has a menu with the commands of the page, and after
// them those of the frame.
import { computed, onScopeDispose, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import AppIcon from './AppIcon.vue';
import AppMenu from './AppMenu.vue';
import { asideWidth, panelEdge, panelRoom } from './asidePane';
import { barCommands, barIsOnCard, barIsTight, barMenuButton, barWidth, nameInBar, pageHasHeading, places, wayBack, type BarCommand } from './bar';
import { sideEnd } from './sideList';
import WayBackLink from './WayBackLink.vue';
import { NARROW, PHONE, useMedia, useSize } from '../lib/useSize';
import { useVisited } from './visited';

const props = withDefaults(defineProps<{
  name?: string;
  /** The name is as large as the title of a page. */
  large?: boolean;
  /** Where the name leads. */
  to?: string;
  /** Nothing beside the page leads to the view before, so the bar does. */
  leadsBack?: boolean;
  /** Those of the frame, for the menu of a tight bar. */
  commands?: BarCommand[];
}>(), { name: undefined, to: undefined, commands: () => [] });
watch(() => props.name, (name = '') => { nameInBar.value = name; }, { immediate: true, flush: 'sync' });
onScopeDispose(() => {
  nameInBar.value = '';
  barWidth.value = 0;
});

const { beside, tools } = places;
const bar = ref<HTMLElement | null>(null);
const size = useSize(bar);
watch(() => size.width, (width) => { barWidth.value = width; }, { flush: 'sync' });

const narrow = useMedia(NARROW);
const phone = useMedia(PHONE);
const visited = useVisited();
/** A phone has room for one, and its own gesture for the other. */
const ways = computed(() => !back.value && props.leadsBack && (visited.before.value || (!phone.value && visited.after.value)));
const back = computed(() => (narrow.value || wayBack.value?.over ? wayBack.value : undefined));
const afterName = computed(() => (!narrow.value || sideEnd.value > 0) && !!back.value?.over && !!back.value.afterName);

const groups = computed(() => [barCommands.value, props.commands].filter((g) => g.length));
const menu = computed(() => groups.value.flatMap((g, n) => g.map((c, i) => ({ ...c, id: `${n} ${i}`, separated: i ? c.separated : n > 0 }))));
const dot = computed(() => ['warn', 'run'].find((is) => menu.value.some((c) => c.dot === is)));
const more = ref<{ button: HTMLElement | null } | null>(null);
watch(() => more.value?.button ?? null, (button) => { barMenuButton.value = button; });
const run = (id: string) => menu.value.find((c) => c.id === id)?.run();
</script>

<template>
  <header ref="bar" class="topbar cover cover--head" :class="{ 'topbar--tight': barIsTight, 'topbar--card': barIsOnCard }" :style="{ '--side': `${sideEnd}px`, '--aside': `${asideWidth}px` }">
    <span v-if="asideWidth && panelRoom === asideWidth" class="topbar__cast" aria-hidden="true" />
    <div v-if="panelEdge && asideWidth && panelRoom" class="topbar__edge" aria-hidden="true" @pointerdown="panelEdge.pull" @dblclick="panelEdge.reset" />
    <slot name="before" />
    <WayBackLink v-if="back && !afterName" :to="back" />
    <button v-else-if="ways && phone" type="button" class="icon-btn topbar__back" aria-label="Back" title="Back" @click="visited.back"><AppIcon name="chevron-left" :size="20" /></button>
    <span v-else-if="ways" class="topbar__ways">
      <button type="button" class="icon-btn" aria-label="Back" title="Back" :disabled="!visited.before.value" @click="visited.back"><AppIcon name="back" /></button>
      <button type="button" class="icon-btn" aria-label="Forward" title="Forward" :disabled="!visited.after.value" @click="visited.forward"><AppIcon name="forward" /></button>
    </span>
    <slot v-if="!back?.over || afterName" name="name">
      <component :is="pageHasHeading ? 'span' : 'h1'" v-if="name" class="topbar__name" :class="{ 'topbar__name--large': large }">
        <RouterLink v-if="to" :to="to">{{ name }}</RouterLink>
        <template v-else>{{ name }}</template>
      </component>
    </slot>
    <WayBackLink v-if="back && afterName" :to="back" />
    <div ref="beside" class="topbar__beside" />
    <div class="topbar__end">
      <div ref="tools" class="topbar__tools" />
      <div class="topbar__always">
        <slot />
        <AppMenu
          v-if="barIsTight && menu.length" ref="more" :items="menu" label="More actions"
          :button-class="`icon-btn topbar__more${dot ? ` topbar__more--${dot}` : ''}`" @select="run"
        />
      </div>
    </div>
  </header>
</template>
