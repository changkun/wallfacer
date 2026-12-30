<script setup lang="ts">
// Puts a field in which a person writes, or the main step of what is open, at the foot of a
// phone. In a wider window it stands where the page has it. A field that takes the place of
// another one has a line above it that names it and puts it away.
import { computed, onBeforeUpdate, onScopeDispose, onUpdated, ref, watch } from 'vue';
import { PHONE, useMedia } from '../lib/useSize';
import AppIcon from './AppIcon.vue';
import { fieldOf, provideAtFoot, useFoot, type AtFootAs } from './foot';
import { bringIntoView } from './motion';

const props = withDefaults(defineProps<{
  as?: AtFootAs;
  /** What the field is for, where another one gives way to it. */
  about?: string;
  /** What the button says that puts it away. */
  leave?: string;
  /** It is a text to read as much as to write, and stays in the page. */
  stays?: boolean;
  /** Its part of the page is out of sight. */
  hidden?: boolean;
}>(), { as: 'field', about: undefined, leave: undefined });
const emit = defineEmits<{ leave: [] }>();

const foot = useFoot();
const phone = useMedia(PHONE);
const to = computed(() => (phone.value && !props.stays && !props.hidden ? foot?.el.value ?? null : null));
provideAtFoot(computed(() => !!to.value));

const id = Symbol(props.as);
function go() {
  const at = foot?.has.findIndex((it) => it.id === id) ?? -1;
  if (at >= 0) foot!.has.splice(at, 1);
}
watch(to, (there) => {
  go();
  if (there) foot!.has.push({ id, as: props.as });
}, { immediate: true, flush: 'sync' });
onScopeDispose(go);
// What is moved in a document loses the focus. Whoever puts a part out of sight gives it to something else.
const box = ref<HTMLElement | null>(null);
let had: HTMLElement | null = null;
onBeforeUpdate(() => { had = box.value?.contains(document.activeElement) ? document.activeElement as HTMLElement : null; });
onUpdated(() => { if (!props.hidden && had?.isConnected && document.activeElement !== had) had.focus(); });
// A field with a way out is for one place of the page, which the person sees above it while they write.
const spot = ref<HTMLElement | null>(null);
watch(spot, (el) => {
  if (!el) return;
  const { top } = el.getBoundingClientRect();
  if (top < innerHeight / 6 || top > innerHeight / 3) bringIntoView(el, { block: 'start' });
}, { flush: 'post' });
const shown = computed(() => !to.value || props.as !== 'field' || fieldOf(foot!) === id);
</script>

<template>
  <span v-if="to && leave" ref="spot" class="at-foot__spot" />
  <Teleport :to="to ?? 'body'" :disabled="!to">
    <div v-show="shown" ref="box" class="at-foot" :class="to && ['at-foot--there', `at-foot--${as}`]">
      <div v-if="to && about" class="at-foot__about">
        <span>{{ about }}</span>
        <button v-if="leave" type="button" class="icon-btn" :aria-label="leave" :title="leave" @click="emit('leave')"><AppIcon name="close" :size="14" /></button>
      </div>
      <slot :there="!!to" />
    </div>
  </Teleport>
</template>

<style scoped>
.at-foot__spot {
  display: block;
  scroll-margin-top: 20vh;
}
/* Who reads it matters to somebody who writes. */
.at-foot:has(.md-field--resting) > .at-foot__about:not(:has(button)) {
  display: none;
}
/* The one button of the page there takes the line, or what is beside it leaves of that, and is
   drawn as high as it is pressed. */
.at-foot--step {
  display: flex;
}
.at-foot--step > :deep(*) {
  flex: 1;
}
.at-foot--step :deep(.btn:not(.sm, .quiet)) {
  flex: 1;
  height: var(--touch);
}
.at-foot:not(.at-foot--there) {
  display: contents;
}
.at-foot--there {
  min-width: 0;
}
.at-foot__about {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 2px 6px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.at-foot__about > span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
