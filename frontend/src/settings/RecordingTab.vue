<script setup lang="ts">
// Who writes down what is said, in a recording and in place of typing.
import type { SpeechSettings } from '../api/types';
import type { SpeechBy } from '../api/types.gen';
import { t } from '../i18n';
import { SOUND_KEEP, SPEECH_BY } from '../lib/labels';
import { call, type BodyOf } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';
import ChangedSetting from './ChangedSetting.vue';
import { languages } from './speechLanguages';
import SpeechProgram from './SpeechProgram.vue';
import SpeechService from './SpeechService.vue';
import SpeechTry from './SpeechTry.vue';

const settings = useResource((signal) => call('GET /api/speech', { signal }));
const config = useConfigStore();

/** Shows what the server has after a change. The fields for text ask it whether one can speak in place of typing. */
async function changed(now: Promise<SpeechSettings>) {
  settings.data.value = await now;
  await config.load();
}
const save = (body: BodyOf<'PATCH /api/speech'>) => changed(call('PATCH /api/speech', { body }));
const saving = useAction(save, { failed: t('The change was not saved.') });

/** What leaves this computer with a service is said where one is chosen. */
const HINTS: Partial<Record<SpeechBy, string>> = { service: t('Sends each recording with the note title and the names of the participants') };
const BY = (Object.keys(SPEECH_BY) as SpeechBy[]).map((value) => ({ value, label: SPEECH_BY[value], hint: HINTS[value] }));
const LANGUAGES = [{ value: '', label: t('Automatic') }, ...languages()];
</script>

<template>
  <LoadState :of="settings" failed="The settings could not be loaded.">
    <template #default="{ value: now }">
      <SettingsCard title="Recording" bare>
        <div class="row">
          <span class="row-main"><span class="row-title">Transcription</span></span>
          <AppSelect small class="row-end" aria-label="Transcription" :options="BY" :model-value="now.by" :disabled="saving.busy()" @update:model-value="saving.run({ by: $event })" />
        </div>
        <div v-if="now.by !== 'nobody'" class="row">
          <span class="row-main"><span class="row-title">Language</span></span>
          <AppSelect small class="row-end" aria-label="Language" :options="LANGUAGES" :model-value="now.language" :disabled="saving.busy()" @update:model-value="saving.run({ language: $event })" />
        </div>
        <ChangedSetting
          v-if="now.by !== 'nobody' && now.keep !== 'not'" label="Keep recordings" :value="SOUND_KEEP[now.keep]" title="By default until transcribed"
          :reset="() => save({ keep: 'not' })"
        />
      </SettingsCard>
      <SpeechProgram v-if="now.by === 'program'" :program="now.program" :save="save" />
      <SpeechService v-if="now.by === 'service'" :service="now.service" :changed="changed" />
      <SpeechTry v-if="now.by !== 'nobody' && now.problem !== 'no_address'" :problem="now.problem" />
    </template>
  </LoadState>
</template>
