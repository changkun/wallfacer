<script setup lang="ts">
// The service that writes down what is said, and the key for it.
import { computed, reactive, watch } from 'vue';
import { api } from '../api/client';
import type { SpeechSettings } from '../api/types';
import { useAction } from '../ui/action';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ service: SpeechSettings['service']; changed: (now: Promise<SpeechSettings>) => Promise<void> }>();

const typed = reactive({ address: '', model: '', key: '' });
const reset = () => Object.assign(typed, { address: props.service.address, model: props.service.model, key: '' });
watch(() => props.service, reset, { immediate: true });
const isChanged = computed(() => typed.address.trim() !== props.service.address || typed.model.trim() !== props.service.model || !!typed.key.trim());

const saving = useAction(() => props.changed(api('PUT', '/api/speech/service', {
  address: typed.address.trim(), model: typed.model.trim(), ...(typed.key.trim() && { key: typed.key.trim() }),
})), { failed: 'The service was not saved.', inline: true });
const forgetting = useAction(() => props.changed(api('DELETE', '/api/speech/service')), { failed: 'The service was not forgotten.' });
function discard() {
  reset();
  saving.clearError();
}
</script>

<template>
  <SettingsCard title="The service">
    <template v-if="service.address" #state>
      <button type="button" class="btn quiet danger" :disabled="forgetting.busy()" @click="forgetting.run()">Forget it</button>
    </template>
    <label class="row row-stacks">
      <span class="row-main">
        <span class="row-title">Address</span>
        <span class="row-help">Of OpenAI, of Groq, or of a program with the same interface that runs on this computer or at home.</span>
      </span>
      <input v-model="typed.address" class="row-end field" type="text" inputmode="url" aria-label="Address" placeholder="https://api.openai.com" autocomplete="off" spellcheck="false">
    </label>
    <label class="row row-stacks">
      <span class="row-main"><span class="row-title">Model</span></span>
      <input v-model="typed.model" class="row-end field" type="text" aria-label="Model" placeholder="gpt-transcribe" autocomplete="off" spellcheck="false">
    </label>
    <label class="row row-stacks">
      <span class="row-main"><span class="row-title">Key</span></span>
      <input v-model="typed.key" class="row-end field" type="password" aria-label="Key" :placeholder="service.has_key ? 'Saved' : 'Not set'" autocomplete="off" spellcheck="false">
    </label>
    <template v-if="isChanged" #foot>
      <span class="speech-service__wrong"><span v-if="saving.error.value" role="alert">{{ saving.error.value }}</span></span>
      <button type="button" class="btn quiet" :disabled="saving.busy()" @click="discard">Discard</button>
      <button type="button" class="btn sm" :disabled="saving.busy()" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
    </template>
  </SettingsCard>
</template>

<style scoped>
.speech-service__wrong {
  flex: 1;
  color: var(--err-ink);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
</style>
