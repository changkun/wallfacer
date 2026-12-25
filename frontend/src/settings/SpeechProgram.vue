<script setup lang="ts">
// The program and the model with which this computer writes down what is said.
import { computed, ref } from 'vue';
import type { SpeechSettings } from '../api/types';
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
  { value: OTHER, label: 'Another file' },
]);
const choosing = useAction((model: string) => props.save({ model }), { failed: 'The model was not chosen.' });
async function choose(path: string) {
  otherFile.value = path === OTHER;
  if (path !== OTHER) await choosing.run(path);
}
</script>

<template>
  <SettingsCard title="whisper-cli">
    <SpeechPath
      label="Program" :value="program.path" :placeholder="program.found || '/opt/homebrew/bin/whisper-cli'" :save="(path) => save({ program: path })"
      :help="program.found ? `Found at ${program.found}. Enter a path only to use another one.` : 'It was not found. On a Mac, “brew install whisper.cpp” installs it. If you have it somewhere else, enter its path.'"
    />
    <div v-if="program.models.length" class="row">
      <span class="row-main">
        <span class="row-title">Model</span>
        <span class="row-help">A larger one makes fewer mistakes and takes longer.</span>
      </span>
      <AppSelect
        class="row-end" aria-label="Model" placeholder="Choose…" :options="options" :model-value="own ? OTHER : program.model || 'none'"
        :disabled="choosing.busy()" @update:model-value="choose"
      />
    </div>
    <SpeechPath
      v-if="own" label="File of the model" :value="isFound ? '' : program.model" placeholder="/…/ggml-large-v3-turbo.bin" :save="(path) => save({ model: path })"
      help="A file whose name begins with ggml, such as ggml-large-v3-turbo.bin with 1.6 GB. Wallfacer finds the files in ~/.cache/whisper.cpp by itself."
    >
      <a class="btn quiet" href="https://huggingface.co/ggerganov/whisper.cpp/tree/main" target="_blank" rel="noopener">Get a model <AppIcon name="external" /></a>
    </SpeechPath>
  </SettingsCard>
</template>
