<script setup lang="ts">
// What the agent says it did. A long answer has half of the window until somebody opens it, so
// that what is open stays in sight.
import { computed, ref, watch } from 'vue';
import AgentText from '../../files/AgentText.vue';
import { useSize } from '../../lib/useSize';
import AppIcon from '../../ui/AppIcon.vue';

defineProps<{ text: string }>();

/** Less than this is not worth a press. */
const LEFT = 80;
const all = ref(false);
const content = ref<HTMLElement | null>(null);
const size = useSize(content);
const isLong = computed(() => size.height > innerHeight / 2 + LEFT);
const isCut = computed(() => isLong.value && !all.value);

const box = ref<HTMLElement | null>(null);
// Tab does not lead to a link that is not to be seen.
watch([isCut, () => size.height], () => {
  const end = box.value?.getBoundingClientRect().bottom ?? 0;
  for (const el of content.value?.querySelectorAll<HTMLElement>('a, button, [tabindex]') ?? []) {
    el.style.visibility = isCut.value && el.getBoundingClientRect().top > end ? 'hidden' : '';
  }
}, { flush: 'post' });
</script>

<template>
  <div>
    <div ref="box" :class="{ 'result--cut': isCut }"><div ref="content"><AgentText :text="text" /></div></div>
    <button v-if="isLong" type="button" class="btn quiet at-edge" :aria-expanded="all" @click="all = !all">{{ all ? t('Less') : t('More') }} <AppIcon :name="all ? 'chevron-up' : 'chevron-down'" :size="12" /></button>
  </div>
</template>

<style scoped>
/* What is cut off ends in the ground, so that nobody takes it for the end. */
.result--cut {
  max-height: 50dvh;
  overflow: hidden;
  mask-image: linear-gradient(black calc(100% - 48px), transparent);
}
</style>
