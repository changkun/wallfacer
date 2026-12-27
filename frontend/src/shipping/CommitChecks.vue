<script setup lang="ts">
// The checks of one commit, those that failed first, with the end of the log of
// each and a way to run it again. So "what is broken?" needs no other tab.
import { onScopeDispose, ref } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { Check, CheckList } from '../api/types.gen';
import { elapsed } from '../lib/format';
import { useNow } from '../lib/useNow';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import CheckLog from './CheckLog.vue';
import StateDot from './StateDot.vue';
import { CHECK } from './facts';

const props = defineProps<{ folder: string; commit: string; /** The number of its pull request, for which GitHub says what is required. */ pull?: number }>();
const emit = defineEmits<{ changed: [] }>();

const EVERY_MS = 30_000;
const now = useNow();
const checks = useResource((signal) => {
  const query = new URLSearchParams({ folder: props.folder, commit: props.commit });
  if (props.pull) query.set('pull', String(props.pull));
  return api<Full<CheckList>>('GET', inWorkspace(`/shipping/checks?${query}`), undefined, signal);
}, { reloadOn: [() => props.commit] });
const again = setInterval(() => {
  if (!document.hidden && checks.data.value?.checks.some((c) => c.state === 'running')) void checks.reload();
}, EVERY_MS);
onScopeDispose(() => { clearInterval(again); });

const log = ref(0);
const rerun = useAction(async (check: Full<Check>) => {
  await api('POST', inWorkspace(`/shipping/checks/${check.id}/rerun`), { folder: props.folder });
  if (log.value === check.id) log.value = 0;
  await checks.reload();
  emit('changed');
}, { failed: 'The check was not run again.', key: (check) => String(check.id) });

const took = (check: Full<Check>) => (check.started_at ? elapsed(check.started_at, check.ended_at ?? '', now.value) : '');
</script>

<template>
  <LoadState :of="checks" :lines="2" failed="The checks could not be loaded." :is-empty="(got) => !got.checks.length">
    <template #default="{ value }">
      <ul class="checks">
        <li v-for="check in value.checks" :key="`${check.id} ${check.name}`" class="check">
          <StateDot class="check__dot" :dot="CHECK[check.state].dot" :label="CHECK[check.state].text" />
          <a v-if="check.url" class="check__name" :href="check.url" target="_blank" rel="noopener">{{ check.name }}</a>
          <span v-else class="check__name">{{ check.name }}</span>
          <span class="check__text">{{ [took(check), check.required && 'required', check.text].filter(Boolean).join(' · ') }}</span>
          <template v-if="check.id && check.state === 'failed'">
            <button type="button" class="btn quiet" :aria-expanded="log === check.id" @click="log = log === check.id ? 0 : check.id">Log</button>
            <button type="button" class="btn quiet" :disabled="rerun.busy(String(check.id))" @click="rerun.run(check)">Run again</button>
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
  gap: 0 8px;
  min-height: 28px;
  font-size: var(--fs-base);
}
.check__name {
  overflow: hidden;
  max-width: 100%;
  color: var(--ink);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
a.check__name:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.check__text {
  flex: 1 1 120px;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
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
