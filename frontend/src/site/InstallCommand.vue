<script setup lang="ts">
// The command that installs Wallfacer, with a button that copies it. Where the
// browser refuses the clipboard, the command is selected instead.
import { computed, onBeforeUnmount, ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useT } from '../i18n';
import { INSTALL_COMMAND } from './platform';

const t = useT();
const command = ref<HTMLElement>();
const state = ref<'idle' | 'copied' | 'selected'>('idle');
const word = computed(() => t.value({ idle: 'wf.dl.copy', copied: 'wf.dl.copied', selected: 'wf.dl.copy.failed' }[state.value]));
let calm: ReturnType<typeof setTimeout> | undefined;
onBeforeUnmount(() => clearTimeout(calm));

async function copy() {
  try {
    await navigator.clipboard.writeText(INSTALL_COMMAND);
    state.value = 'copied';
  } catch {
    window.getSelection()?.selectAllChildren(command.value!);
    state.value = 'selected';
  }
  clearTimeout(calm);
  calm = setTimeout(() => { state.value = 'idle'; }, 2500);
}
</script>

<template>
  <div class="install-command">
    <code ref="command">{{ INSTALL_COMMAND }}</code>
    <button type="button" :class="{ done: state !== 'idle' }" @click="copy">
      <AppIcon :name="state === 'copied' ? 'check' : 'copy'" :size="14" />
      <span aria-live="polite">{{ word }}</span>
    </button>
  </div>
</template>

<style scoped>
.install-command {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  max-width: 100%;
  padding: 8px 8px 8px 14px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-md);
  background: var(--bg-sunk);
  text-align: left;
}
code {
  overflow-x: auto;
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 12px;
  white-space: nowrap;
}
button {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-pill);
  background: var(--bg-card);
  color: var(--ink-2);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}
button:hover {
  border-color: var(--accent);
  color: var(--ink);
}
button.done {
  border-color: var(--accent);
  color: var(--accent-ink);
}
@media (max-width: 560px) {
  .install-command {
    flex-direction: column;
    padding: 12px;
  }
  code {
    white-space: normal;
    overflow-wrap: anywhere;
  }
}
</style>
