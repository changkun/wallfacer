<script setup lang="ts">
// The way from finished work to its release, as the steps that it takes: merge and release,
// and before them the check that a suggestion can have. A press on a step shows what can be
// chosen for it. What is typed is saved when the person leaves the field.
import { computed, ref, watch } from 'vue';
import type { Shipping } from '../api/types.gen';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import { MERGE, RELEASE, type Choice } from './choices';

const props = defineProps<{
  shipping: Shipping;
  /** The command that a suggestion runs before a merge. Undefined where the hooks of a workspace say it. */
  check?: string;
  /** What it is about, for those who do not see the page. */
  of: string;
  /** It is only shown. */
  fixed?: boolean;
  /** It is a proposal for others, whose own commands stay where it names none. */
  proposed?: boolean;
}>();
const emit = defineEmits<{ change: [Shipping]; check: [string] }>();

type Step = 'check' | 'merge' | 'release';
const open = ref<Step | null>(null);

interface Shown { id: Step; name: string; icon: IconName; hue: string; value: string; code?: boolean; /** Nothing happens here. */ off?: boolean }
const unchecked = computed(() => (props.proposed ? 'Set by each workspace' : 'No check'));
const steps = computed<Shown[]>(() => {
  const { shipping: { land, release, command }, check } = props;
  return [
    ...(check === undefined ? [] : [{ id: 'check', name: 'Check', icon: 'test', hue: 'var(--hue-2)', value: check || unchecked.value, code: !!check, off: !check } as const]),
    { id: 'merge', name: 'Merge', icon: MERGE[land].icon, hue: 'var(--hue-1)', value: MERGE[land].name },
    { id: 'release', name: 'Release', icon: RELEASE[release].icon, hue: 'var(--hue-5)', value: release === 'tag' && command ? command : RELEASE[release].name, code: release === 'tag' && !!command, off: release === 'none' },
  ];
});

const command = ref('');
// By what it says: the server tells the choices again whenever anything of the workspace has changed.
watch(() => props.shipping.command, (now) => { command.value = now; }, { immediate: true });
function change(part: Partial<Shipping>) {
  const next = { ...props.shipping, ...part };
  if ((Object.keys(part) as (keyof Shipping)[]).some((k) => next[k] !== props.shipping[k])) emit('change', next);
}

const all = <V extends string>(choices: Record<V, Choice>) => (Object.keys(choices) as V[]).map((value) => ({ value, ...choices[value] }));
const cards = computed(() => {
  if (open.value === 'merge') return all(MERGE).map((c) => ({ ...c, on: c.value === props.shipping.land, choose: () => change({ land: c.value }) }));
  if (open.value === 'release') return all(RELEASE).map((c) => ({ ...c, on: c.value === props.shipping.release, choose: () => change({ release: c.value }) }));
  return [];
});
</script>

<template>
  <div class="flow" role="group" :aria-label="`From a finished task to a release, in ${of}`">
    <div class="flow__steps" :class="{ 'flow__steps--checked': check !== undefined }">
      <template v-for="(step, i) in steps" :key="step.id">
        <AppIcon v-if="i" class="flow__arrow" name="forward" :size="16" />
        <component
          :is="fixed ? 'div' : 'button'" class="flow__step" :class="{ 'flow__step--off': step.off }" :style="{ '--of-step': step.hue }"
          :type="fixed ? undefined : 'button'" :aria-expanded="fixed ? undefined : open === step.id" @click="fixed || (open = open === step.id ? null : step.id)"
        >
          <span class="flow__mark"><AppIcon :name="step.icon" :size="18" /></span>
          <span class="flow__words"><span class="flow__name">{{ step.name }}</span>{{ ' ' }}<component :is="step.code ? 'code' : 'span'" class="flow__value" :title="step.value">{{ step.value }}</component></span>
          <AppIcon v-if="!fixed" class="flow__more" name="chevron-down" :size="13" />
        </component>
        <div v-if="open === step.id && !fixed" class="flow__open" :style="{ '--of-step': step.hue }">
          <label v-if="step.id === 'check'" class="flow__field">
            <span>Command that must pass before a merge</span>
            <input :value="check" class="field flow__command" type="text" :placeholder="unchecked" autocomplete="off" spellcheck="false" @change="emit('check', ($event.target as HTMLInputElement).value.trim())">
          </label>
          <div v-else class="flow__cards">
            <button v-for="card in cards" :key="card.value" type="button" class="flow__card" :aria-pressed="card.on" @click="card.choose()">
              <AppIcon :name="card.icon" :size="18" />
              <span class="flow__card-name">{{ card.name }}</span>
              <span class="flow__card-does">{{ card.does }}</span>
            </button>
          </div>
          <label v-if="step.id === 'release' && shipping.release === 'tag'" class="flow__field">
            <span>Release command</span>
            <input v-model="command" class="field flow__command" type="text" :placeholder="proposed ? 'Set by each workspace' : 'make release VERSION={version}'" autocomplete="off" spellcheck="false" @change="change({ command: command.trim() })">
            <small>Optional. Without one, Wallfacer pushes the tag. <code>{version}</code> becomes the version.</small>
          </label>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.flow {
  container-type: inline-size;
}
/* The steps are one line, and what is open of one is below all of them. */
.flow__steps {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
  column-gap: 8px;
}
.flow__steps--checked {
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr) auto minmax(0, 1fr);
}
.flow__arrow {
  color: var(--ink-4);
}
.flow__step,
.flow__arrow {
  grid-row: 1;
}
.flow__step {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 8px 10px 8px 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  text-align: left;
  transition: background-color var(--dur-hover);
}
button.flow__step:hover {
  background: var(--bg-hover);
}
.flow__step[aria-expanded='true'] {
  border-color: var(--ink-4);
}
.flow__mark {
  flex: none;
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: var(--r-sm);
  background: var(--of-step);
  color: var(--hue-fg);
}
.flow__step--off .flow__mark {
  background: var(--bg-active);
  color: var(--ink-3);
}
.flow__words {
  flex: 1;
  display: grid;
  min-width: 0;
  line-height: 1.35;
}
.flow__name {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.flow__value {
  overflow: hidden;
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.flow__more {
  color: var(--ink-4);
  transition: transform var(--dur-hover);
}
.flow__step[aria-expanded='true'] .flow__more {
  transform: rotate(180deg);
}
.flow__open {
  display: grid;
  gap: 14px;
  grid-row: 2;
  grid-column: 1 / -1;
  margin-top: 14px;
}
.flow__cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 8px;
}
.flow__card {
  display: grid;
  align-content: start;
  gap: 2px;
  padding: 12px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  text-align: left;
  transition: background-color var(--dur-hover);
}
.flow__card:hover {
  background: var(--bg-hover);
}
.flow__card > svg {
  margin-bottom: 6px;
  color: var(--of-step);
}
.flow__card[aria-pressed='true'] {
  border-color: var(--ink);
  box-shadow: inset 0 0 0 1px var(--ink);
}
.flow__card-name {
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.flow__card-does {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
.flow__field {
  display: grid;
  gap: 6px;
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.flow__field small {
  color: var(--ink-3);
  font-size: inherit;
}
.flow__command {
  width: 100%;
  font-family: var(--font-mono);
}
.flow__command::placeholder {
  font-family: var(--font-sans);
}
/* Where they have no room beside each other, they go down, each with what is open of it. */
@container (max-width: 520px) {
  .flow__steps {
    grid-template-columns: minmax(0, 1fr);
    row-gap: 4px;
  }
  .flow__step,
  .flow__arrow,
  .flow__open {
    grid-row: auto;
  }
  .flow__arrow {
    justify-self: center;
    transform: rotate(90deg);
  }
  .flow__open {
    margin: 4px 0;
  }
}
</style>
