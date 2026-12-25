<script setup lang="ts">
// The switches of the automation, one press away from the board.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { useConfigStore } from '../stores/config';
import AutomationSwitches from './AutomationSwitches.vue';
import { anyAutomation } from './automation';

const config = useConfigStore();
const working = computed(() => anyAutomation(config.server));

const open = ref(false);
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value, { align: 'end' });
useLayer(panel, () => open.value, { modal: false, anchor: button, close });
</script>

<template>
  <button
    ref="button" type="button" class="icon-btn automation" :class="{ on: open, 'automation--working': working }"
    :title="working ? 'Automation: on' : 'Automation: off'" :aria-label="working ? 'Automation: on' : 'Automation: off'"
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
  background: var(--accent);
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
