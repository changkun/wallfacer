<script setup lang="ts">
// How the console looks and works in this browser. A choice counts at once.
import { storeToRefs } from 'pinia';
import { ENTER, MOD_ENTER, useChatPrefs } from '../chat/prefs';
import { usePrefsStore, PALETTES, THEMES } from '../stores/prefs';
import AppSegments from '../ui/AppSegments.vue';
import SettingsCard from './SettingsCard.vue';

const prefs = usePrefsStore();
const { theme, palette } = storeToRefs(prefs);
const chat = useChatPrefs();

const SEND_WITH = [
  { value: 'enter', label: ENTER },
  { value: 'cmd-enter', label: MOD_ENTER },
] as const;
</script>

<template>
  <SettingsCard title="Appearance">
    <div class="row">
      <span class="row-main">
        <span class="row-title">Theme</span>
        <span class="row-help">System: light or dark, as this computer is.</span>
      </span>
      <AppSegments class="row-end" label="Theme" :options="THEMES" :model-value="theme" @update:model-value="prefs.setTheme" />
    </div>
    <fieldset class="row palettes">
      <legend class="palettes__legend">
        <span class="row-title">Colors</span>
        <span class="row-help">In both the light and the dark theme.</span>
      </legend>
      <div class="palettes__list">
        <label v-for="p in PALETTES" :key="p.name" class="palette" :class="{ on: palette === p.name }">
          <input type="radio" name="palette" :value="p.name" :checked="palette === p.name" @change="prefs.setPalette(p.name)">
          <span class="palette__swatch" aria-hidden="true"><i v-for="c in p.swatches" :key="c" :style="{ background: c }" /></span>
          {{ p.label }}
          <span v-if="p.name === 'clay'" class="row-help palette__note">Default</span>
        </label>
      </div>
    </fieldset>
  </SettingsCard>
  <SettingsCard title="Chat">
    <div class="row">
      <span class="row-main">
        <span class="row-title">Send a message with</span>
        <span class="row-help">{{ chat.sendWith === 'enter' ? `Shift+${ENTER}` : ENTER }} begins a new line.</span>
      </span>
      <AppSegments v-model="chat.sendWith" class="row-end" label="Send a message with" :options="SEND_WITH" />
    </div>
  </SettingsCard>
</template>

<style scoped>
.palettes {
  display: block;
  margin: 0;
  border-width: 1px 0 0;
}
.palettes__legend {
  /* A legend is drawn on the border of its fieldset unless it floats. */
  float: left;
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: 100%;
  margin-bottom: 10px;
  padding: 0;
}
.palettes__list {
  clear: both;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 8px;
}
.palette {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 42px;
  padding: 0 12px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  cursor: pointer;
}
.palette:hover {
  border-color: var(--rule-2);
}
.palette.on {
  border-color: var(--accent-line);
  background: var(--accent-soft);
}
.palette:focus-within:has(:focus-visible) {
  outline: 2px solid var(--accent-ring);
  outline-offset: 2px;
}
.palette > input {
  position: absolute;
  opacity: 0;
}
.palette__swatch {
  display: grid;
  flex: none;
  grid-template-columns: 1fr 1fr;
  width: 24px;
  height: 24px;
  overflow: hidden;
  border: 1px solid var(--rule);
  border-radius: 50%;
}
.palette__note {
  margin-left: auto;
  color: var(--ink-2);
}
</style>
