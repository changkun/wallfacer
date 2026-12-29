<script setup lang="ts">
// The switches of the automation, one press away from the board.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useBarPanel } from '../ui/bar';
import AutomationSwitches from './AutomationSwitches.vue';
import { useAutomation, useStopped } from './automation';

const automation = useAutomation();
const working = computed(() => Object.values(automation.value).some(Boolean));
const stopped = useStopped();
const says = computed(() => {
  if (stopped.value.size) return 'Automation: a part has stopped';
  return working.value ? 'Automation: on' : 'Automation: off';
});

const { open, button, panel, style, close } = useBarPanel(() => ({
  id: 'automation', label: says.value, icon: 'automation', dot: stopped.value.size ? 'warn' : undefined,
}));
</script>

<template>
  <button
    v-if="!barIsTight" ref="button" type="button" class="icon-btn automation"
    :class="{ on: open, 'automation--working': working, 'automation--stopped': stopped.size }" :title="says" :aria-label="says"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  ><AppIcon name="automation" /></button>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="automation-panel pop" role="dialog" aria-label="Automation" :style="style">
      <AutomationSwitches />
      <RouterLink to="/settings?tab=execution" @click="close">Limits and other settings</RouterLink>
    </div>
  </Teleport>
</template>

<style scoped>
.automation {
  position: relative;
}
.automation--working::after {
  content: '';
  position: absolute;
  top: 5px;
  right: 5px;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--run);
}
.automation--stopped::after {
  background: var(--warn);
}
.automation-panel {
  z-index: var(--z-layer);
  width: 320px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.automation-panel > a {
  padding: 10px 14px;
  border-top: 1px solid var(--rule);
  color: var(--accent-ink);
}
</style>
