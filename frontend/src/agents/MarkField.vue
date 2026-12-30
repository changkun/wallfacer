<script setup lang="ts">
// The mark of an agent in its form. A press shows the icons that it can have. Its color comes
// from the name.
import { computed, ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import MarkTile from '../ui/MarkTile.vue';
import { usePlace } from '../ui/place';
import { AGENT_ICONS, iconOf, markOf, type AgentIcon } from './marks';

const icon = defineModel<string>({ required: true });
defineProps<{ name: string }>();

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const style = usePlace(button, panel, () => open.value);
useLayer(panel, () => open.value, { modal: false, anchor: button, close: () => { open.value = false; }, initialFocus: () => panel.value?.querySelector<HTMLElement>('[aria-pressed="true"]') ?? null });

const drawn = computed(() => iconOf({ icon: icon.value }));
const ICONS = Object.entries(AGENT_ICONS) as [AgentIcon, { label: string }][];
function choose(to: string) {
  icon.value = to;
  open.value = false;
}
</script>

<template>
  <button ref="button" type="button" class="mark-field" aria-label="Icon" title="Change the icon" aria-haspopup="true" :aria-expanded="open" @click="open = !open"><MarkTile v-bind="markOf({ icon }, name || t('Agent'))" :size="44" /><AppIcon name="chevron-down" :size="13" /></button>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="mark-field__icons" role="group" aria-label="Icons" :style="style">
      <button type="button" class="icon-btn" :class="{ on: !drawn }" aria-label="First letter of the name" title="First letter of the name" :aria-pressed="!drawn" @click="choose('')">{{ (name.trim() || 'A').slice(0, 1).toUpperCase() }}</button>
      <button v-for="[id, { label }] in ICONS" :key="id" type="button" class="icon-btn" :class="{ on: drawn === id }" :aria-label="label" :title="label" :aria-pressed="drawn === id" @click="choose(id)"><AppIcon :name="id" /></button>
    </div>
  </Teleport>
</template>

<style scoped>
.mark-field {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0;
  border: none;
  border-radius: var(--r-lg);
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.mark-field:hover {
  color: var(--ink);
}
.mark-field__icons {
  z-index: var(--z-layer);
  display: grid;
  grid-template-columns: repeat(7, auto);
  gap: 2px;
  padding: 6px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
}
</style>
