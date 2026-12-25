<script setup lang="ts">
// What a person decides before a recording: that all agree, and what is recorded.
import { ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { SETTINGS_RECORDING } from '../lib/links';
import { getStored, setStored } from '../lib/storage';
import { canShareSound } from '../recording/sound';
import { useConfigStore } from '../stores/config';
import AppDialog from '../ui/AppDialog.vue';

defineProps<{ /** There is a recording of this note already. */ agreed: boolean; busy: boolean; error: string }>();
const emit = defineEmits<{ close: []; record: [call: boolean] }>();
const config = useConfigStore();

const CALL = 'wallfacer-record-call';
const shares = canShareSound();
const call = ref(shares && getStored(CALL) === 'on');
watch(call, (on) => setStored(CALL, on ? 'on' : 'off'));
const record = ref<HTMLElement | null>(null);
</script>

<template>
  <AppDialog open title="Record this note" :initial-focus="() => record" @close="emit('close')">
    <p v-if="!agreed" class="ask__agree">Everybody who can be heard has to agree. Without that, recording is a crime in some countries.</p>
    <fieldset v-if="shares" class="ask__what">
      <legend class="eyebrow">What is recorded</legend>
      <label><input v-model="call" type="radio" name="record" :value="false"> <span>The microphone</span></label>
      <label>
        <input v-model="call" type="radio" name="record" :value="true">
        <span>The microphone and the sound of the call <small v-if="call">The browser asks next what to share: choose the tab with the call, or the whole screen, and switch on its sound. The picture is not used.</small></span>
      </label>
    </fieldset>
    <p v-if="!config.server?.speech" class="ask__then">
      Nothing is chosen yet that writes down what is said. The recording is kept until something is. <RouterLink class="link" :to="SETTINGS_RECORDING">Choose it in the settings</RouterLink>
    </p>
    <p v-if="error" class="ask__error" role="alert">{{ error }}</p>
    <template #foot>
      <button type="button" class="btn ghost" @click="emit('close')">Cancel</button>
      <button ref="record" type="button" class="btn" :disabled="busy" @click="emit('record', call)">{{ busy ? 'Waiting for the browser…' : agreed ? 'Record' : 'All agree, record' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
p {
  margin: 0;
  line-height: 1.5;
}
.ask__agree {
  font-size: var(--fs-md);
}
.ask__what {
  display: grid;
  gap: 8px;
  margin: 14px 0 0;
  padding: 0;
  border: 0;
}
.ask__what legend {
  margin-bottom: 8px;
  padding: 0;
}
.ask__what label {
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.ask__what small {
  display: block;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
.ask__then {
  margin-top: 14px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.ask__error {
  margin-top: 14px;
  color: var(--err-ink);
}
</style>
