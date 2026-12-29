<script setup lang="ts">
// What a review has found: its problems, and who has voted how.
import { computed } from 'vue';
import type { HookOutcome, HookRun, WorkVerdict } from '../../api/types.gen';
import { ApiError } from '../../api/client';
import { HOOK_OUTCOME, type Glyph } from '../../lib/labels';
import { logoOf, modelName } from '../../models/models';
import { call } from '../../stores/call';
import { useConfigStore } from '../../stores/config';
import { inWorkspace } from '../../stores/openWorkspace';
import LoadState from '../../ui/LoadState.vue';
import LogoMark from '../../ui/LogoMark.vue';
import { useResource } from '../../ui/resource';
import StateGlyph from '../../ui/StateGlyph.vue';
import CheckList from './CheckList.vue';
import HookAnswers from './HookAnswers.vue';
import { problemsOf } from './problems';
import RunAgain from './RunAgain.vue';

const props = defineProps<{ task: string; run: HookRun; /** Runs the review again, where that is possible now. */ again?: () => Promise<unknown> }>();
const config = useConfigStore();

const GLYPH: Record<HookOutcome, Glyph> = { passed: 'done', failed: 'failed', impossible: 'wait', stopped: 'cancelled' };

// A review of an earlier version has only its text.
const verdict = useResource(async (signal): Promise<WorkVerdict | null> => {
  try {
    return await call('GET /tasks/{id}/hooks/{run}/verdict', { id: props.task, run: props.run.id, signal });
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}, { forgetOn: [() => props.run.id] });

const output = computed(() => inWorkspace(`/tasks/${props.task}/hooks/${props.run.id}/output`));
const markOf = (model: string) => ({ logo: logoOf(config.server, model), name: modelName(config.server, model) });
const several = computed(() => (verdict.data.value?.votes.length ?? 0) > 1);
/** Of one reviewer alone all of them are. */
const problems = computed(() => (verdict.data.value ? problemsOf(verdict.data.value).map(({ models, ...p }) => ({ ...p, by: several.value ? models.map(markOf) : undefined })) : []));
const votes = computed(() => (verdict.data.value?.votes ?? []).map(({ model = '', outcome }) => ({ ...markOf(model), outcome })));
</script>

<template>
  <LoadState v-slot="{ value }" :of="verdict" failed="The review could not be loaded." :lines="(run.problems ?? 0) + 1">
    <HookAnswers v-if="!value" :run="run" :output="output" />
    <CheckList v-else-if="problems.length" :checks="problems" label="Problems" />
    <div class="found__foot">
      <ul v-if="value" class="found__votes" aria-label="Reviewers">
        <li v-for="(v, i) in votes" :key="i">
          <LogoMark :name="v.logo" plain :size="14" /> {{ v.name }}
          <StateGlyph v-if="several" :glyph="GLYPH[v.outcome]" :label="HOOK_OUTCOME[v.outcome]" :size="13" />
        </li>
      </ul>
      <RunAgain v-if="again" :again="again" />
    </div>
  </LoadState>
</template>

<style scoped>
.found__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
}
.found__votes {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  min-width: 0;
  margin: 0;
  padding: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
}
.found__votes > li {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
</style>
