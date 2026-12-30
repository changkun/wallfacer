<script setup lang="ts">
// The program and the model with which this computer writes down what is said.
import { computed, ref } from 'vue';
import type { SpeechSettings } from '../api/types';
import { t } from '../i18n';
import { bytes } from '../lib/format';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import SpeechPath from './SpeechPath.vue';

const props = defineProps<{ program: SpeechSettings['program']; save: (change: { program?: string; model?: string }) => Promise<void> }>();

const OTHER = '';
const otherFile = ref(false);
const isFound = computed(() => props.program.models.some((m) => m.path === props.program.model));
const own = computed(() => otherFile.value || !props.program.models.length || (!!props.program.model && !isFound.value));
const options = computed(() => [
  ...props.program.models.map(({ path, name, size }) => ({ value: path, label: `${name}, ${bytes(size)}`, hint: path })),
  { value: OTHER, label: t('Other…') },
]);
const choosing = useAction((model: string) => props.save({ model }), { failed: t('The model was not chosen.') });
async function choose(path: string) {
  otherFile.value = path === OTHER;
  if (path !== OTHER) await choosing.run(path);
}
</script>

<template>
  <SettingsCard title="whisper-cli">
    <SpeechPath
      label="Program" :value="program.path" :placeholder="program.found || '/…/whisper-cli'" :save="(path) => save({ program: path })"
      :first="program.found ? undefined : t('Not found. On macOS, run “brew install whisper.cpp”.')"
    />
    <div v-if="program.models.length" class="row">
      <span class="row-main"><span class="row-title">Model</span></span>
      <AppSelect
        small class="row-end" aria-label="Model" placeholder="Choose…" :options="options" :model-value="own ? OTHER : program.model || 'none'"
        :disabled="choosing.busy()" @update:model-value="choose"
      />
    </div>
    <SpeechPath
      v-if="own" label="Model file" :value="isFound ? '' : program.model" placeholder="/…/ggml-large-v3-turbo.bin" :save="(path) => save({ model: path })"
    >
      <a class="btn quiet" href="https://huggingface.co/ggerganov/whisper.cpp/tree/main" target="_blank" rel="noopener">Download <AppIcon name="external" /></a>
    </SpeechPath>
  </SettingsCard>
</template>
