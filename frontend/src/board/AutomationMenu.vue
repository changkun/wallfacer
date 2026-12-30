<script setup lang="ts">
// The switches of the automation, one press away from the board.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppPanel from '../ui/AppPanel.vue';
import { barIsTight, useBarPanel } from '../ui/bar';
import AutomationSwitches from './AutomationSwitches.vue';
import { useAutomation, useStopped } from './automation';

const automation = useAutomation();
const working = computed(() => Object.values(automation.value).some(Boolean));
const stopped = useStopped();
const says = computed(() => {
  if (stopped.value.size) return t('Automation: stopped by an error');
  return working.value ? t('Automation: on') : t('Automation: off');
});

const { open, button, anchor } = useBarPanel(() => ({
  id: 'automation', label: says.value, icon: 'automation', dot: stopped.value.size ? 'warn' : undefined,
}));
</script>

<template>
  <button
    v-if="!barIsTight" ref="button" type="button" class="icon-btn automation"
    :class="{ on: open, 'automation--working': working, 'automation--stopped': stopped.size }" :title="says" :aria-label="says"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  ><AppIcon name="automation" /></button>
  <AppPanel v-model:open="open" :anchor="anchor" label="Automation" align="end" to-look-at>
    <div class="automation-panel">
      <div class="automation-panel__head">
        <span>Automation</span>
        <RouterLink class="icon-btn" to="/settings?tab=execution" aria-label="Automation settings" title="Settings" @click="open = false"><AppIcon name="settings" /></RouterLink>
      </div>
      <AutomationSwitches />
    </div>
  </AppPanel>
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
  width: 248px;
  padding: 0 4px 4px;
}
.automation-panel__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 2px 0 14px;
  color: var(--ink-3);
}
</style>
