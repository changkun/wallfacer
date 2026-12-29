<script setup lang="ts">
// The color behind the drawing. It is part of the drawing, and saved with it.
import AppDialog from '../ui/AppDialog.vue';
import { GROUNDS } from './grounds';

defineProps<{ open: boolean; color: string; dark: boolean }>();
const emit = defineEmits<{ choose: [color: string]; close: [] }>();
</script>

<template>
  <AppDialog :open="open" title="Background" @close="emit('close')">
    <div class="grounds" :class="{ 'grounds--dark': dark }" role="radiogroup" aria-label="Background">
      <label v-for="g in GROUNDS" :key="g.color" :title="g.name">
        <input type="radio" name="ground" :aria-label="g.name" :checked="g.color === color" @change="emit('choose', g.color)">
        <span :style="{ background: g.color }" />
      </label>
      <label title="Custom">
        <input type="color" aria-label="Custom" :value="/^#[0-9a-f]{6}$/i.test(color) ? color : GROUNDS[0].color" @change="emit('choose', ($event.target as HTMLInputElement).value)">
      </label>
    </div>
  </AppDialog>
</template>

<style scoped>
.grounds {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  padding: 4px 0; /* for the ring of the chosen one */
}
.grounds > label {
  position: relative;
  width: 44px;
  height: 44px;
  cursor: pointer;
}
.grounds > label > span,
.grounds input[type="color"] {
  display: block;
  box-sizing: border-box;
  width: 100%;
  height: 100%;
  padding: 0;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
}
/* As Excalidraw shows the drawing in the dark. */
.grounds--dark > label > span {
  filter: invert(93%) hue-rotate(180deg);
}
.grounds input[type="radio"] {
  position: absolute;
  inset: 0;
  margin: 0;
  opacity: 0;
  cursor: pointer;
}
.grounds input:checked + span {
  box-shadow: 0 0 0 2px var(--bg-card), 0 0 0 4px var(--accent);
}
.grounds input:focus-visible + span {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
</style>
