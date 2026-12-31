<script setup lang="ts">
// Whether the work holds, from all who check something. What is open is a line each, at whose end is
// what has it put right; everything else is one line that opens.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import { t, tn } from '../../i18n';
import { call } from '../../stores/call';
import { useAction } from '../../ui/action';
import LoadingLines from '../../ui/LoadingLines.vue';
import LoadState from '../../ui/LoadState.vue';
import { useTaskActions } from '../actions';
import CheckList from './CheckList.vue';
import { isOpen, toFix, type Check, type Standing } from './checks';
import { useHookChecks } from './hookChecks';
import OpenSection from './OpenSection.vue';
import { useRequirementChecks } from './requirementChecks';
import RunAgain from './RunAgain.vue';
import { useToSettle } from './toSettle';

const props = defineProps<{ task: TaskRecord }>();

const now = () => props.task;
const sources = [useRequirementChecks(now), useHookChecks(now)];
const toSettle = useToSettle(now);
const actions = useTaskActions();

/** Nothing can be checked yet, so there are the requirements alone. */
const ahead = computed(() => props.task.status === 'backlog');
const waiting = computed(() => props.task.status === 'waiting');
const title = computed(() => (ahead.value ? t('Requirements') : waiting.value ? t('Open', { as: 'to settle' }) : t('Checks')));

const ORDER: Standing[] = ['failed', 'unclear', 'running'];
const all = computed(() => sources.flatMap((s) => s.checks.value));
const open = computed((): Check[] => (ahead.value ? all.value
  : [...toSettle.value, ...all.value.filter(isOpen).sort((a, b) => ORDER.indexOf(a.standing!) - ORDER.indexOf(b.standing!))]));

const COUNTED: Partial<Record<Standing, (n: number) => string>> = { passed: (n) => tn(n, '{0} check passed', '{0} checks passed'), shown: (n) => tn(n, '{0} requirement checked', '{0} requirements checked') };
const list = markRaw(CheckList);
/** What needs nobody: what has passed, what the agent has checked, and what is not looked at now. */
const rest = computed((): Check[] => {
  if (ahead.value) return [];
  const left = all.value.filter((c) => !isOpen(c)).sort((a, b) => Number(b.standing === 'passed') - Number(a.standing === 'passed'));
  // One alone says more by its name, in the same room. Its word says how it stands.
  if (left.length < 2) return left.map((c) => ({ ...c, standing: undefined }));
  const kinds = new Map<string, number>();
  for (const { standing, word } of left) {
    const kind = standing && standing in COUNTED ? standing : word.toLowerCase();
    kinds.set(kind, (kinds.get(kind) ?? 0) + 1);
  }
  const name = [...kinds].map(([kind, n]) => COUNTED[kind as Standing]?.(n) ?? t('{0} {1}', { as: 'checks and their state' }, n, kind)).join(t(', '));
  return [{ key: 'rest', name, word: '', opens: { is: list, props: { checks: left, label: t('Checks') } } }];
});

const failed = computed(() => sources.filter((s) => s.failed && s.of?.error.value));
/** What is still to come and has its room until then. The lines that are there wait for it, which would move them. */
const coming = computed(() => sources.flatMap(({ of, room }) => (room && of?.data.value === undefined && !of?.error.value ? [room()] : [])));
const waits = computed(() => coming.value.some((r) => r.open || r.rest));
const openLines = computed(() => open.value.length + coming.value.reduce((n, r) => n + r.open + (ahead.value ? r.rest : 0), 0));
const hasRest = computed(() => !ahead.value && (rest.value.length > 0 || coming.value.some((r) => r.rest)));

const fixing = useAction((checks: readonly Check[]) => call('POST /tasks/{id}/feedback', { id: props.task.id, body: { message: toFix(checks) } }), { failed: t('The message was not sent.') });
const fixable = computed(() => (waiting.value ? open.value.filter((c) => c.fix) : []));
</script>

<template>
  <OpenSection v-if="openLines || failed.length" :title="title">
    <template #tools>
      <button v-if="fixable.length > 1" type="button" class="btn quiet lead" title="Send all to the agent" :disabled="fixing.busy()" @click="fixing.run(fixable)">Fix all</button>
    </template>
    <LoadState v-for="s in failed" :key="s.failed" :of="s.of!" :failed="s.failed!" />
    <div v-if="waits && openLines" class="coming" :style="{ '--lines': openLines }"><LoadingLines :lines="openLines" /></div>
    <CheckList v-else-if="open.length" :checks="open" :label="title" :plain="ahead">
      <template #step="{ check }">
        <button v-if="waiting && check.fix" type="button" class="btn quiet" :class="{ 'at-end': !check.step }" title="Send to the agent" :disabled="fixing.busy()" @click="fixing.run([check])">Fix</button>
        <button v-if="check.step" type="button" class="btn quiet at-end" :class="{ merges: check.step.merges }" :title="check.step.title" :disabled="actions.busy(task)" @click="actions.run(task, check.step.id)">{{ check.step.label }}</button>
        <RunAgain v-else-if="check.again && !check.fix" class="at-end" :again="check.again" />
      </template>
    </CheckList>
  </OpenSection>
  <div v-if="waits && hasRest" class="folded coming"><LoadingLines :lines="1" /></div>
  <CheckList v-else-if="hasRest" class="folded" :checks="rest" label="Checked" />
</template>

<style scoped>
/* As high as the lines will be. */
.coming {
  min-height: calc(var(--lines, 1) * max(var(--h-control), var(--touch)));
  overflow: hidden;
}
</style>
