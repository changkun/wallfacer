<script setup lang="ts">
// How the console looks in this browser, its language, and which key sends. A choice counts at once.
import { storeToRefs } from 'pinia';
import { chooseLanguage, chosenLanguage, LANGUAGES, t, type Language } from '../i18n';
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

/** Each language has its own name, so that a person finds it in a console that they cannot read. */
const SPOKEN: { value: Language | 'auto'; label: string }[] = [
  { value: 'auto', label: t('Automatic') },
  ...(Object.keys(LANGUAGES) as Language[]).map((value) => ({ value, label: LANGUAGES[value].name })),
];
const spoken = chosenLanguage() ?? 'auto';
const speakAs = (value: Language | 'auto') => chooseLanguage(value === 'auto' ? undefined : value);
</script>

<template>
  <SettingsCard title="General" bare>
    <div class="row">
      <span class="row-main"><span class="row-title">Theme</span></span>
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
    <div class="row">
      <span class="row-main"><span class="row-title">Language</span></span>
      <AppSegments class="row-end" label="Language" :options="SPOKEN" :model-value="spoken" @update:model-value="speakAs" />
    </div>
    <div class="row">
      <span class="row-main"><span class="row-title" title="Send messages with">Send with</span></span>
      <AppSegments v-model="chat.sendWith" class="row-end" label="Send messages with" :options="SEND_WITH" />
    </div>
  </SettingsCard>
</template>

<style scoped>
.palettes {
  display: block;
  margin: 0;
  padding-block: 5px 12px;
  border-width: 0;
}
.palettes__legend {
  /* A legend is drawn on the border of its fieldset unless it floats. */
  float: left;
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: 100%;
  margin-bottom: 6px;
  padding: 0;
}
.palettes__list {
  clear: both;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  gap: 4px;
  /* The pictures begin on the edge of the words above. */
  margin-inline: -6px;
}
.palette {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  padding: 0 6px;
  border-radius: var(--r-md);
  font-size: var(--fs-base);
  cursor: pointer;
}
.palette:hover {
  background: var(--bg-hover);
}
.palette.on {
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
  background: var(--bg-deep);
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
