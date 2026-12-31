<script setup lang="ts">
// The work of a project, in the order in which the person needs it: what waits for them, what is
// done now, what begins later, and what has landed, with the button for its release. On a phone, where
// less of it is in sight, what begins later is the last, as on the board.
import { computed, onMounted, ref, toRef } from 'vue';
import { RouterLink } from 'vue-router';
import { statusHead } from '../board/columns';
import { ONE_COLUMN } from '../board/folding';
import { date } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useMedia } from '../lib/useSize';
import type { Repository } from '../shipping/facts';
import ReleaseButton from '../shipping/ReleaseButton.vue';
import ReleaseDialog from '../shipping/ReleaseDialog.vue';
import { useTaskStore } from '../stores/tasks';
import AppIcon from '../ui/AppIcon.vue';
import ListHead from '../ui/ListHead.vue';
import LoadState from '../ui/LoadState.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { useWhileSeen } from '../ui/whileSeen';
import LineGroup from './LineGroup.vue';
import type { Line, ProjectWork } from './work';
import WaitingCard from './WaitingCard.vue';

const [WAITING, PROGRESS, BACKLOG, DONE] = (['waiting', 'progress', 'backlog', 'done'] as const).map(statusHead);

const props = defineProps<{ work: ProjectWork; /** What the names of the tasks shown have. */ words: string }>();
const tasks = useTaskStore();
const now = useNow();
const list = {
  data: computed({ get: () => (tasks.loaded ? tasks.tasks : undefined), set: () => {} }),
  error: toRef(tasks, 'error'),
  loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
  reload: tasks.refresh,
};

const found = <T extends Line>(lines: T[]) => lines.filter(({ name }) => props.words.toLowerCase().split(/\s+/).every((word) => name.toLowerCase().includes(word)));
const waiting = computed(() => found(props.work.waiting.value));
const inProgress = computed(() => found(props.work.inProgress.value));
const later = computed(() => found(props.work.later.value));
const merged = computed(() => props.work.merged.value.map((g) => ({ ...g, lines: found(g.lines) })).filter((g) => g.lines.length));
const done = computed(() => found(props.work.done.value));
const { released, severalRepositories: several, shipping } = props.work;
const isEmpty = computed(() => !waiting.value.length && !inProgress.value.length && !later.value.length && !merged.value.length && !done.value.length);

const onPhone = useMedia(ONE_COLUMN);
/** What stands below it would be moved by it. */
const isLandedKnown = computed(() => shipping.data.value !== undefined || !!shipping.error.value);

// A deployment and what others have merged change without a word to the console.
const EVERY_MS = 30_000;
onMounted(() => { if (!shipping.loading.value) void shipping.reload(); });
useWhileSeen(shipping.reload, EVERY_MS);

const releasing = ref<Repository | null>(null);
async function wasReleased() {
  releasing.value = null;
  await shipping.reload();
}
</script>

<template>
  <LoadState :of="list" failed="The tasks could not be loaded." :lines="8">
    <div class="work">
      <section v-if="waiting.length" :aria-label="WAITING.name">
        <ListHead class="work__head" :name="WAITING.name" :count="waiting.length"><StateGlyph :glyph="WAITING.glyph!" label="" /></ListHead>
        <ul class="list-cards"><WaitingCard v-for="one in waiting" :key="one.id" :of="one" /></ul>
      </section>
      <LineGroup v-if="inProgress.length" :name="PROGRESS.name" :glyph="PROGRESS.glyph!" :lines="inProgress" />
      <LineGroup v-if="later.length && !onPhone" :name="BACKLOG.name" :glyph="BACKLOG.glyph!" :lines="later" />
      <LoadState :of="shipping" failed="What has landed could not be loaded." :lines="onPhone ? 2 + later.length : 2">
        <LineGroup v-for="g in merged" :key="g.id" name="Merged" glyph="merged" :lines="g.lines" :more="g.more" :note="several ? g.repository?.name : undefined">
          <template v-if="g.repository?.by_tag" #head><ReleaseButton :repository="g.repository" quiet @release="releasing = g.repository" /></template>
        </LineGroup>
        <LineGroup v-if="done.length" :name="DONE.name" glyph="done" :lines="done" />
        <p v-if="isEmpty && words.trim()" class="list-none">No tasks match “{{ words.trim() }}”.</p>
        <p v-else-if="isEmpty" class="work__none">{{ work.cards.value.length ? t('No open tasks') : t('No tasks yet') }}</p>
        <ul v-if="released.length && !words.trim()" class="list-rows work__released" aria-label="Releases">
          <li v-for="r in released" :key="r.id">
            <RouterLink class="list-row" :to="r.to">
              <AppIcon name="tag" :size="16" />
              <span class="list-row__name work__tag">{{ r.tag }}</span>
              <span class="list-row__beside">{{ [several && r.repository, date(r.at, now)].filter(Boolean).join(' · ') }}</span>
              <span v-if="r.live" class="list-row__end work__live">Live</span>
            </RouterLink>
          </li>
        </ul>
      </LoadState>
      <LineGroup v-if="later.length && onPhone && isLandedKnown" :name="BACKLOG.name" :glyph="BACKLOG.glyph!" :lines="later" />
    </div>
    <ReleaseDialog v-if="releasing" :repository="releasing" @close="releasing = null" @released="wasReleased" />
  </LoadState>
</template>

<style scoped>
.work {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.work__head {
  gap: 9px;
  min-height: var(--h-control);
}
@media (max-width: 768px) {
  .work .list-cards {
    margin-top: 4px; /* as on the board, where the head stays over them */
  }
}
.work__none {
  margin: 6px 0;
  color: var(--ink-3);
}
.work__released .list-row {
  gap: 9px;
}
.work__released .list-row > svg {
  color: var(--ink-2);
}
.work__tag {
  font-weight: var(--fw-medium);
}
.work__released .list-row__beside,
.work__live {
  font-size: var(--fs-sm);
}
.work__live {
  color: var(--ok-ink);
}
</style>
