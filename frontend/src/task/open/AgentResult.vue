<script setup lang="ts">
// What the agent says it did. A long answer has half of the window until somebody opens it, so
// that what is open stays in sight.
import { computed, ref } from 'vue';
import AgentText from '../../files/AgentText.vue';
import { useSize } from '../../lib/useSize';

defineProps<{ text: string }>();

/** Less than this is not worth a press. */
const LEFT = 80;
const all = ref(false);
const content = ref<HTMLElement | null>(null);
const size = useSize(content);
const isLong = computed(() => size.height > innerHeight / 2 + LEFT);
</script>

<template>
  <div>
    <div :class="{ 'result--cut': isLong && !all }"><div ref="content"><AgentText :text="text" /></div></div>
    <button v-if="isLong" type="button" class="btn quiet at-edge" :aria-expanded="all" @click="all = !all">{{ all ? 'Less' : 'More' }}</button>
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
