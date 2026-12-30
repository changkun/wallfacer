<script setup lang="ts">
// An app that was started: how it stands, its page, and what it prints. One slot is for the
// front of the bar, the other for what can be done with the output.
import { computed, ref } from 'vue';
import { CHECKOUT, listOf } from '../hooks/hooks';
import { t } from '../i18n';
import { shortAddress } from '../lib/format';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import FollowedOutput from '../ui/FollowedOutput.vue';
import { useAction } from '../ui/action';
import AppPage from './AppPage.vue';
import { FOLDER, leastOf, standingOf, usePreviews, type Running } from './previews';

const props = defineProps<{
  preview: Running;
  /** What was changed under it after it had started, or ''. */
  changed?: string;
}>();
const emit = defineEmits<{ change: [] }>();
defineSlots<{ default(): unknown; output(p: { text: string; ended: boolean }): unknown }>();

const previews = usePreviews();
const workspace = useOpenWorkspaceStore();
const TONE = { preparing: 'run', starting: 'run', running: 'ok', ended: 'err' } as const;
const least = computed(() => leastOf(props.preview));
const several = computed(() => props.preview.programs.length > 1);

const pages = computed(() => props.preview.programs.filter((p) => p.phase === 'running' && p.address));
const chosenPage = ref('');
const page = computed(() => pages.value.find((p) => p.name === chosenPage.value) ?? pages.value[0]);
const width = ref<'full' | 'phone'>('full');
const loads = ref(0);

const outputOf = (of: string, program: string) => inWorkspace(`/previews/${of}/output?${new URLSearchParams({ program })}`);
const chosenOutput = ref('');
const printing = computed(() => props.preview.programs.find((p) => p.name === chosenOutput.value) ?? least.value);
const asked = ref(false);
/** It is all there is while there is no page, and it says what went wrong. */
const needed = computed(() => !page.value || least.value?.phase === 'ended');
const showsOutput = computed(() => asked.value || needed.value);
const names = (programs: { name: string }[]) => programs.map((p) => ({ value: p.name, label: p.name }));

const starting = useAction((prepare: boolean) => previews.start(props.preview.of, prepare), { failed: t('The app was not restarted.') });
const stopping = useAction(() => previews.stop(props.preview.of), { failed: t('The app was not stopped.') });
/** The working copies have hooks that get them ready; the person's own folders get none. */
const hasHooks = computed(() => {
  const of = workspace.state?.workspace;
  return props.preview.of !== FOLDER && !!of?.folders.some((folder) => listOf(of, folder, CHECKOUT).length);
});
const more = computed((): MenuItem<'again' | 'prepare' | 'change'>[] => [
  { id: 'again', label: t('Restart'), icon: 'refresh' },
  ...hasHooks.value ? [{ id: 'prepare', label: t('Rerun hooks'), hint: t('Then restarts'), icon: 'refresh' } as const] : [],
  { id: 'change', label: t('Edit command…'), icon: 'edit', separated: true },
]);
function choose(id: 'again' | 'prepare' | 'change') {
  if (id === 'change') emit('change');
  else void starting.run(id === 'prepare');
}
</script>

<template>
  <div class="running">
    <slot />
    <span v-if="least" class="state" :class="[`state-${TONE[least.phase]}`, { pulse: least.phase === 'preparing' || least.phase === 'starting' }]" role="status">
      {{ several && least.phase !== 'running' ? t('{0}: {1}', least.name, standingOf(least)) : standingOf(least) }}
    </span>
    <AppSelect v-if="pages.length > 1" small :model-value="page.name" aria-label="Page" :options="names(pages)" @update:model-value="chosenPage = $event" />
    <a v-if="page" class="running__address" :href="page.address" target="_blank" rel="noopener" title="Open in new tab">{{ shortAddress(page.address!) }} <AppIcon name="external" :size="12" /></a>
    <div class="running__tools">
      <template v-if="page?.framed">
        <AppSegments v-model="width" class="running__width" compact label="Page width" :options="[{ value: 'full', label: t('Full') }, { value: 'phone', label: t('Phone') }]" />
        <button type="button" class="icon-btn sm" aria-label="Reload" title="Reload" @click="loads++"><AppIcon name="refresh" :size="13" /></button>
      </template>
      <button v-if="!needed" type="button" class="btn quiet" :aria-expanded="asked" @click="asked = !asked">Output</button>
      <button v-if="least?.phase === 'ended'" type="button" class="btn quiet lead" :disabled="starting.busy()" @click="starting.run(false)">Restart</button>
      <button type="button" class="btn quiet" :disabled="stopping.busy()" @click="stopping.run()">{{ least?.phase === 'ended' && !page ? t('Close') : t('Stop') }}</button>
      <AppMenu :items="more" label="App actions" button-class="icon-btn sm" @select="choose" />
    </div>
  </div>
  <p v-if="changed" class="running__changed">{{ changed }} <button type="button" class="link" :disabled="starting.busy()" @click="starting.run(false)">Restart</button></p>
  <div v-if="showsOutput && printing" class="running__output">
    <AppSelect v-if="several" small :model-value="printing.name" aria-label="Output of" :options="names(preview.programs)" @update:model-value="chosenOutput = $event" />
    <FollowedOutput :path="outputOf(preview.of, printing.name)" :run="preview.started_at" :of="printing.name" :ended="printing.phase === 'ended'">
      <template #default="{ text }"><slot name="output" :text="text" :ended="printing.phase === 'ended'" /></template>
    </FollowedOutput>
  </div>
  <AppPage v-if="page" :key="`${page.name} ${preview.started_at} ${loads}`" :address="page.address!" :framed="page.framed" :phone="width === 'phone'" />
</template>

<style scoped>
.running {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}
.running__address {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  min-height: var(--touch);
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.running__address:hover {
  color: var(--ink);
}
.running__tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  margin-left: auto;
}
/* A window as narrow as a phone shows it as one does. */
@media (max-width: 600px) {
  .running__width {
    display: none;
  }
}
.running__changed {
  margin: 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
}
.running__output {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}
.running__output > :last-child {
  width: 100%;
}
</style>
