<script setup lang="ts">
// Something to do, as an agent took it from the note: a line of the text, with what can be made
// of it at its end. It opens to what is known about it. Once it is a task or a spec, the line has the state
// of that and leads to it.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import CreateButton from './CreateButton.vue';
import { useDraft } from './draft';
import { useMade } from './made';
import ProposalBody from './ProposalBody.vue';
import { dismiss, makeTask, type Note, type Proposal } from './server';

const props = defineProps<{ note: Note; proposal: Proposal }>();
const emit = defineEmits<{ change: [Note] }>();
const draft = useDraft();
const made = useMade(() => props.proposal);
const open = ref(false);

const making = useAction(async () => emit('change', await makeTask(props.note.id, props.proposal.id)), { failed: t('The task was not created.') });
const dismissing = useAction(async (to: boolean) => emit('change', await dismiss(props.note.id, props.proposal.id, to)), {
  failed: (to) => (to ? t('The proposal was not dismissed.') : t('The proposal was not restored.')),
});
const busy = computed(() => making.busy() || dismissing.busy());
const create = (kind: 'task' | 'spec') => (kind === 'spec' ? draft.askForSpec(props.proposal) : void making.run());
</script>

<template>
  <div class="to-do" :class="{ 'to-do--dismissed': proposal.dismissed }" role="group" :aria-label="proposal.title">
    <div class="to-do__row">
      <span class="to-do__mark"><StateGlyph v-if="made?.glyph" :glyph="made.glyph" label="" :size="14" /><template v-else-if="made || proposal.dismissed">•</template><AppIcon v-else :name="open ? 'chevron-down' : 'chevron-right'" :size="13" /></span>
      <template v-if="proposal.dismissed">
        <s class="to-do__name">{{ proposal.title }}</s>
        <button type="button" class="btn quiet" :disabled="busy" @click="dismissing.run(false)">Restore</button>
      </template>
      <template v-else-if="made">
        <RouterLink class="to-do__name" :to="made.to">{{ made.name }}</RouterLink>
        <span class="to-do__far">{{ made.far }}</span>
      </template>
      <template v-else>
        <button type="button" class="to-do__name" :aria-expanded="open" @click="open = !open">{{ proposal.title }}<span v-if="proposal.for" class="to-do__for"> For {{ proposal.for }}</span></button>
        <CreateButton :kind="proposal.kind" :disabled="busy" @click="create(proposal.kind)" />
      </template>
    </div>
    <ProposalBody v-if="open && !made && !proposal.dismissed" :proposal="proposal" :busy="busy" @discuss="draft.discuss(note, proposal)" @dismiss="dismissing.run(true)" @create="create" />
  </div>
</template>

<style scoped>
.to-do {
  font-size: var(--fs-base);
}
.to-do__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 2px;
  min-height: max(32px, var(--touch));
  border-radius: var(--r-sm);
}
.to-do__row:hover {
  background: var(--bg-hover);
}
/* Where the bullets of the text are. */
.to-do__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 20px;
  color: var(--ink-3);
}
.to-do__name {
  flex: 1;
  min-width: 0;
  padding: 4px 0;
  color: var(--ink);
  font: inherit;
  text-align: left;
  text-decoration: none;
  overflow-wrap: anywhere;
}
/* The whole line is pressed. */
.to-do__name:not(s)::before {
  content: '';
  position: absolute;
  inset: 0;
}
.to-do__row > .btn {
  position: relative;
  flex: none;
}
.to-do__for,
.to-do__far {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.to-do__for {
  margin-left: 4px;
}
.to-do__far {
  flex: none;
  max-width: 45%;
  padding-right: 9px; /* ends where the words of a button do */
}
@media (max-width: 860px) {
  .to-do__far {
    padding-right: 13px;
  }
}
.to-do--dismissed > .to-do__row > .to-do__name {
  color: var(--ink-3);
}
</style>
