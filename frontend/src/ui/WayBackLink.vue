<script setup lang="ts">
// The way back from the one thing that a page shows, in the bar: an arrow where the list is
// only a window away, and with its words where the thing has taken the place of the list. On a
// phone it is always the same round button, with the name of a thing that the page is a part of
// beside it.
import { RouterLink } from 'vue-router';
import AppIcon from './AppIcon.vue';
import type { WayBack } from './bar';
import { PHONE, useMedia } from '../lib/useSize';

const props = defineProps<{ to: WayBack }>();
const phone = useMedia(PHONE);
/** A press with a key opens the link in another tab, as any link. */
function go(e: MouseEvent, follow: (e: MouseEvent) => unknown) {
  if (!props.to.leave || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return void follow(e);
  e.preventDefault();
  props.to.leave();
}
</script>

<template>
  <RouterLink v-slot="{ href, navigate }" :to="to.to" custom>
    <a v-if="to.over && !phone" :href="href" class="btn quiet at-edge topbar__over" @click="go($event, navigate)"><AppIcon name="chevron-left" :size="14" /> <span>{{ to.label }}</span></a>
    <a v-else :href="href" class="icon-btn topbar__back" :aria-label="to.label" :title="to.label" @click="go($event, navigate)"><AppIcon :name="phone ? 'chevron-left' : 'back'" :size="phone ? 20 : 16" /></a>
    <a v-if="to.named && phone" :href="href" class="topbar__open topbar__to" tabindex="-1" aria-hidden="true" @click="go($event, navigate)">{{ to.label }}</a>
  </RouterLink>
</template>
