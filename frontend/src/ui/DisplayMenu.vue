<script setup lang="ts" generic="V extends View">
// The button with which a person decides how a page shows what it has, see lib/display. The
// page says what there is to choose from; what it does not name is not offered.
import { ref } from 'vue';
import { toggled, type Choice, type Layout, type Line, type View } from '../lib/display';
import AppIcon from './AppIcon.vue';
import AppSelect from './AppSelect.vue';
import AppSwitch from './AppSwitch.vue';
import { useLayer } from './layers';
import { usePlace } from './place';

const props = defineProps<{
  view: V;
  /** Whether it is not the standard of the page. */
  changed: boolean;
  layouts: readonly Layout<V['layout']>[];
  /** What else can be chosen in this layout, in parts with a hairline between them. */
  parts: readonly (readonly Line[])[];
  /** What can be shown of each thing, where a person can decide it. */
  properties?: readonly Choice<V['shown'][number]>[];
}>();
const emit = defineEmits<{ change: [Partial<V>]; reset: [] }>();

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const style = usePlace(button, panel, () => open.value, { align: 'end' });
useLayer(panel, () => open.value, { modal: false, anchor: button, close: () => { open.value = false; } });

const set = (key: string, value: unknown) => emit('change', { [key]: value } as Partial<V>);
const valueOf = (key: string) => props.view[key as keyof V] as string;
const toggle = (one: string) => set('shown', toggled(props.view.shown, one, props.properties!.map((p) => p.value)));
</script>

<template>
  <button ref="button" type="button" class="icon-btn display" :class="{ on: open }" aria-label="Display" title="Display" aria-haspopup="dialog" :aria-expanded="open" @click="open = !open">
    <AppIcon name="sliders" />
    <span v-if="changed" class="display__changed" title="Not the usual view" />
  </button>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="display-menu" role="dialog" aria-label="Display" tabindex="-1" :style="style">
      <div class="display-menu__layouts" role="group" aria-label="Layout">
        <button v-for="l in layouts" :key="l.value" type="button" class="display-menu__layout" :aria-pressed="view.layout === l.value" @click="set('layout', l.value)"><AppIcon :name="l.icon" :size="18" />{{ l.label }}</button>
      </div>
      <div v-for="(part, i) in parts" :key="i" class="display-menu__part">
        <template v-for="line in part" :key="line.key">
          <div v-if="line.options" class="display-menu__row"><span>{{ line.label }}</span><AppSelect :model-value="valueOf(line.key)" :options="[...line.options]" :aria-label="line.label" small @update:model-value="set(line.key, $event)" /></div>
          <AppSwitch v-else class="display-menu__row" :on="!!valueOf(line.key)" :label="line.label" @change="set(line.key, $event)" />
        </template>
      </div>
      <div v-if="properties" class="display-menu__part">
        <span class="display-menu__label">Show</span>
        <div class="display-menu__chips" role="group" aria-label="Show">
          <button v-for="p in properties" :key="p.value" type="button" class="display-menu__chip" :aria-pressed="view.shown.includes(p.value)" @click="toggle(p.value)">{{ p.label }}</button>
        </div>
      </div>
      <div class="display-menu__foot"><button type="button" class="btn quiet" :disabled="!changed" @click="emit('reset')">Reset</button></div>
    </div>
  </Teleport>
</template>

<style scoped>
.display {
  position: relative;
}
.display__changed {
  position: absolute;
  top: 5px;
  right: 5px;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ink);
  box-shadow: 0 0 0 2px var(--bg);
}
.display-menu {
  z-index: var(--z-layer);
  box-sizing: border-box;
  width: 300px;
  max-width: calc(100vw - 16px);
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border: 1px solid var(--rule);
  border-radius: var(--r-xl);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
  font-size: var(--fs-base);
  outline: none;
}
.display-menu__layouts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  padding: 12px 12px 4px;
}
.display-menu__layout {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 58px;
  border: 1px solid transparent;
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.display-menu__layout:hover {
  color: var(--ink);
}
.display-menu__layout[aria-pressed="true"] {
  border-color: var(--rule-2);
  background: var(--bg-card);
  box-shadow: var(--sh-card);
  color: var(--ink);
}
.display-menu__part {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 12px;
}
.display-menu__part + .display-menu__part {
  border-top: 1px solid var(--rule);
}
.display-menu__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 30px;
  color: var(--ink-2);
}
.display-menu__label {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.display-menu__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 2px 0 4px;
}
.display-menu__chip {
  height: 24px;
  padding: 0 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.display-menu__chip:hover {
  border-color: var(--rule-2);
  color: var(--ink);
}
.display-menu__chip[aria-pressed="true"] {
  border-color: transparent;
  background: var(--bg-active);
  color: var(--ink);
}
.display-menu__foot {
  display: flex;
  justify-content: flex-end;
  padding: 6px 8px;
  border-top: 1px solid var(--rule);
}
</style>
