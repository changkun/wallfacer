<script setup lang="ts">
// The one bar over a page: the name of the page, what the page puts beside that and at the
// right (InBar), and in the default slot what is at hand on every page. In a narrow window it
// begins with the way back from the one thing that the page shows, and in every window with the
// one from what lies over the page. Pages that are tabs of one entry have those in the place of
// the name (`name`). A tight bar has a menu with the commands of the page, and after them those of
// the frame.
import { computed, onScopeDispose, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import AppIcon from './AppIcon.vue';
import AppMenu from './AppMenu.vue';
import { asideWidth } from './asidePane';
import { barCommands, barIsOnCard, barIsTight, barMenuButton, barWidth, nameInBar, pageHasHeading, places, wayBack, type BarCommand } from './bar';
import { sideEnd } from './sideList';
import { NARROW, useMedia, useSize } from '../lib/useSize';

const props = withDefaults(defineProps<{
  name?: string;
  /** The name is as large as the title of a page. */
  large?: boolean;
  /** Where the name leads. */
  to?: string;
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
const back = computed(() => (narrow.value || wayBack.value?.over ? wayBack.value : undefined));
/** A press with a key opens the link in another tab, as any link. */
function goBack(e: MouseEvent, follow: (e: MouseEvent) => unknown) {
  if (!back.value?.leave || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return void follow(e);
  e.preventDefault();
  back.value.leave();
}

const groups = computed(() => [barCommands.value, props.commands].filter((g) => g.length));
const menu = computed(() => groups.value.flatMap((g, n) => g.map((c, i) => ({ ...c, id: `${n} ${i}`, separated: i ? c.separated : n > 0 }))));
const dot = computed(() => ['warn', 'run'].find((is) => menu.value.some((c) => c.dot === is)));
const more = ref<{ button: HTMLElement | null } | null>(null);
watch(() => more.value?.button ?? null, (button) => { barMenuButton.value = button; });
const run = (id: string) => menu.value.find((c) => c.id === id)?.run();
</script>

<template>
  <header ref="bar" class="topbar cover" :class="{ 'cover--head': !back?.over, 'topbar--tight': barIsTight, 'topbar--card': barIsOnCard }" :style="{ '--side': `${sideEnd}px`, '--aside': `${asideWidth}px` }">
    <slot name="before" />
    <RouterLink v-if="back" v-slot="{ href, navigate }" :to="back.to" custom>
      <a v-if="back.over" :href="href" class="btn quiet at-edge topbar__over" @click="goBack($event, navigate)"><AppIcon name="chevron-left" :size="14" /> <span>{{ back.label }}</span></a>
      <a v-else :href="href" class="icon-btn topbar__back" :aria-label="back.label" :title="back.label" @click="goBack($event, navigate)"><AppIcon name="back" /></a>
    </RouterLink>
    <slot v-if="!back?.over" name="name">
      <component :is="pageHasHeading ? 'span' : 'h1'" v-if="name" class="topbar__name" :class="{ 'topbar__name--large': large }">
        <RouterLink v-if="to" :to="to">{{ name }}</RouterLink>
        <template v-else>{{ name }}</template>
      </component>
    </slot>
    <div ref="beside" class="topbar__beside" />
    <div ref="tools" class="topbar__tools" />
    <div class="topbar__always">
      <slot />
      <AppMenu
        v-if="barIsTight && menu.length" ref="more" :items="menu" label="More actions"
        :button-class="`icon-btn topbar__more${dot ? ` topbar__more--${dot}` : ''}`" @select="run"
      />
    </div>
  </header>
</template>
