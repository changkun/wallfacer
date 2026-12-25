<script setup lang="ts">
// Who writes down what is said, in a recording and in place of typing.
import { ref } from 'vue';
import { api } from '../api/client';
import type { SpeechSettings } from '../api/types';
import type { SoundKeep, SpeechBy } from '../api/types.gen';
import { SOUND_KEEP, SPEECH_BY } from '../lib/labels';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';
import { languages } from './speechLanguages';
import SpeechProgram from './SpeechProgram.vue';
import SpeechService from './SpeechService.vue';
import SpeechTry from './SpeechTry.vue';

const settings = useResource((signal) => api<SpeechSettings>('GET', '/api/speech', undefined, signal));
const config = useConfigStore();

/** Shows what the server has after a change. The fields for text ask it whether one can speak in place of typing. */
async function changed(now: Promise<SpeechSettings>) {
  settings.data.value = await now;
  await config.load();
}
type Change = Partial<{ by: SpeechBy; program: string; model: string; language: string; keep: SoundKeep }>;
const save = (change: Change) => changed(api('PATCH', '/api/speech', change));
const saving = useAction(save, { failed: 'The change was not saved.' });

const MEANS: Record<SpeechBy, string> = {
  nobody: 'A recording is kept, and can be written down later. Nobody can speak in place of typing.',
  program: 'The program whisper-cli does it, with a model that you choose. Nothing of what is said leaves this computer. While it works, it takes most of the computer.',
  service: 'Each recording is sent there: the voices of all who can be heard, with the title of the note and the names of its people. Unless the service is yours, a company has them then, and those who are recorded should know that.',
};
const BY = Object.keys(MEANS) as SpeechBy[];
const LANGUAGES = [{ value: '', label: 'Found out by itself' }, ...languages()];
const KEEP = (Object.keys(SOUND_KEEP) as SoundKeep[]).map((value) => ({ value, label: SOUND_KEEP[value] }));
const chosen = ref<HTMLInputElement[]>([]);
/** A choice that was not saved is not shown as if it were. */
async function choose(by: SpeechBy) {
  await saving.run({ by });
  for (const input of chosen.value) input.checked = input.value === settings.data.value?.by;
}
</script>

<template>
  <LoadState :of="settings" failed="The settings could not be loaded.">
    <template #default="{ value: now }">
      <SettingsCard title="Who writes down what is said">
        <label v-for="by in BY" :key="by" class="row speech-by">
          <input ref="chosen" type="radio" name="speech-by" :value="by" :checked="now.by === by" :disabled="saving.busy()" @change="choose(by)">
          <span class="row-main"><span class="row-title">{{ SPEECH_BY[by] }}</span><span class="row-help">{{ MEANS[by] }}</span></span>
        </label>
      </SettingsCard>
      <SpeechProgram v-if="now.by === 'program'" :program="now.program" :save="save" />
      <SpeechService v-if="now.by === 'service'" :service="now.service" :changed="changed" />
      <SpeechTry v-if="now.by !== 'nobody'" :problem="now.problem" />

      <SettingsCard title="Recordings">
        <div class="row">
          <span class="row-main">
            <span class="row-title">Language</span>
            <span class="row-help">Choose it when all speak the same one. Short sentences are understood better then.</span>
          </span>
          <AppSelect class="row-end" aria-label="Language" :options="LANGUAGES" :model-value="now.language" :disabled="saving.busy()" @update:model-value="saving.run({ language: $event })" />
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Keep the sound</span>
            <span class="row-help">For what is recorded from now on. Sound that could not be written down is always kept until you delete it.</span>
          </span>
          <AppSelect class="row-end" aria-label="Keep the sound" :options="KEEP" :model-value="now.keep" :disabled="saving.busy()" @update:model-value="saving.run({ keep: $event })" />
        </div>
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped>
.speech-by {
  align-items: baseline;
  cursor: pointer;
}
</style>
