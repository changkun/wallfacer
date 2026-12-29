<script setup lang="ts">
// How the console looks and works in this browser. A choice counts at once.
import { storeToRefs } from 'pinia';
import { ENTER, MOD_ENTER, useChatPrefs } from '../chat/prefs';
import { usePrefsStore, PALETTES, THEMES } from '../stores/prefs';
import AppSegments from '../ui/AppSegments.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const prefs = usePrefsStore();
const { theme, palette, mode } = storeToRefs(prefs);
const chat = useChatPrefs();

const SEND_WITH = [
  { value: 'enter', label: ENTER },
  { value: 'cmd-enter', label: MOD_ENTER },
] as const;
</script>

<template>
  <SettingsCard title="Appearance" bare>
    <div class="row">
      <span class="row-main">
        <span class="row-title">Theme</span>
      </span>
      <AppSegments class="row-end" label="Theme" :options="THEMES" :model-value="theme" @update:model-value="prefs.setTheme" />
    </div>
    <fieldset class="row palettes">
      <legend class="palettes__legend">
        <span class="row-title">Colors</span>
      </legend>
      <div class="palettes__list">
        <label v-for="p in PALETTES" :key="p.name" class="palette" :class="{ on: palette === p.name }">
          <input type="radio" name="palette" :value="p.name" :checked="palette === p.name" @change="prefs.setPalette(p.name)">
          <span class="palette__swatch" :data-palette="p.name" :data-theme="mode" aria-hidden="true"><i /></span>
          {{ p.label }}
        </label>
      </div>
    </fieldset>
  </SettingsCard>
  <SettingsCard title="Chat">
    <div class="row">
      <span class="row-main">
        <span class="row-title">Send a message with</span>
        <span class="row-help">{{ chat.sendWith === 'enter' ? `Shift+${ENTER}` : ENTER }} begins a new line</span>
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
  grid-template-columns: repeat(auto-fill, minmax(118px, 1fr));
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
  border-color: var(--ink-4);
  background: var(--bg-active);
}
.palette:focus-within:has(:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
.palette > input {
  position: absolute;
  opacity: 0;
}
/* A window in small, drawn with the colors of the palette: its ground with the rail, and the
   page with a card and the accent. */
.palette__swatch {
  position: relative;
  flex: none;
  width: 46px;
  height: 32px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: linear-gradient(var(--ground-top), var(--ground-foot));
}
.palette__swatch > i {
  position: absolute;
  inset: 3px 3px 3px 14px;
  border-radius: var(--r-xs);
  background: linear-gradient(var(--accent), var(--accent)) 5px 5px / 9px 3px no-repeat, linear-gradient(var(--ink-4), var(--ink-4)) 5px 11px / 16px 2px no-repeat, var(--bg);
}
.palette__swatch::before {
  content: '';
  position: absolute;
  inset: 6px auto auto 4px;
  width: 6px;
  height: 6px;
  border-radius: var(--r-xs);
  background: var(--gold);
}
</style>
