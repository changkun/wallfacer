<script setup lang="ts">
// The checks of one commit, those that failed first, with the end of the log of
// each and a way to run it again. So "what is broken?" needs no other tab.
import { onScopeDispose, ref } from 'vue';
import type { Check } from '../api/types.gen';
import { t } from '../i18n';
import { elapsed } from '../lib/format';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import CheckLog from './CheckLog.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { CHECK, GLYPH_OF } from './facts';

const props = defineProps<{ folder: string; commit: string; /** The number of its pull request, for which GitHub says what is required. */ pull?: number }>();
const emit = defineEmits<{ changed: [] }>();

const EVERY_MS = 30_000;
const now = useNow();
const checks = useResource(
  (signal) => call('GET /shipping/checks', { query: { folder: props.folder, commit: props.commit, pull: props.pull || undefined }, signal }),
  { reloadOn: [() => props.commit] },
);
const again = setInterval(() => {
  if (!document.hidden && checks.data.value?.checks.some((c) => c.state === 'running')) void checks.reload();
}, EVERY_MS);
onScopeDispose(() => { clearInterval(again); });

const log = ref(0);
const rerun = useAction(async (check: Check) => {
  await call('POST /shipping/checks/{job}/rerun', { job: check.id, body: { folder: props.folder } });
  if (log.value === check.id) log.value = 0;
  await checks.reload();
  emit('changed');
}, { failed: t('The check was not run again.'), key: (check) => String(check.id) });

const took = (check: Check) => (check.started_at ? elapsed(check.started_at, check.ended_at ?? '', now.value) : '');
</script>

<template>
  <LoadState :of="checks" :lines="2" failed="The checks could not be loaded." :is-empty="(got) => !got.checks.length">
    <template #default="{ value }">
      <ul class="checks">
        <li v-for="check in value.checks" :key="`${check.id} ${check.name}`" class="check">
          <StateGlyph class="check__dot" :glyph="GLYPH_OF[CHECK[check.state].dot]" :label="CHECK[check.state].text" />
          <a v-if="check.url" class="check__name" :href="check.url" target="_blank" rel="noopener">{{ check.name }}</a>
          <span v-else class="check__name">{{ check.name }}</span>
          <span class="check__text">{{ [took(check), check.required && t('required'), check.text].filter(Boolean).join(' · ') }}</span>
          <template v-if="check.id && check.state === 'failed'">
            <button type="button" class="btn quiet" :aria-expanded="log === check.id" @click="log = log === check.id ? 0 : check.id">Log <AppIcon class="check__arrow" name="chevron-down" :size="12" /></button>
            <button type="button" class="btn quiet at-end" :disabled="rerun.busy(String(check.id))" @click="rerun.run(check)">Rerun</button>
          </template>
          <div v-if="log === check.id && check.id" class="check__log"><CheckLog :folder="folder" :job="check.id" /></div>
        </li>
      </ul>
    </template>
    <template #empty><p class="checks__none">This commit has no checks.</p></template>
  </LoadState>
</template>

<style scoped>
.checks {
  margin: 0;
  padding: 0;
  list-style: none;
}
.check {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 10px;
  min-height: var(--h-control);
  font-size: var(--fs-base);
}
.check__name {
  overflow: hidden;
  max-width: 100%;
  color: var(--ink);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
  line-height: max(20px, var(--touch));
}
a.check__name:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.check__text {
  flex: 1 1 90px;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.check > .btn + .btn {
  margin-left: -8px;
}
.check__arrow {
  transition: transform var(--dur-hover);
}
[aria-expanded='true'] > .check__arrow {
  transform: rotate(180deg);
}
.check__log {
  flex: 1 1 100%;
  min-width: 0;
}
.checks__none {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
