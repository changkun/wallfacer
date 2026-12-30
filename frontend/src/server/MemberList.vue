<script setup lang="ts">
// The people of an organization. An owner manages them, and everybody can leave.
import { useRouter } from 'vue-router';
import type { OrganizationMember, Role } from '../api/types';
import { t } from '../i18n';
import { labelOf, ROLE } from '../lib/labels';
import SettingsCard from '../ui/SettingsCard.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import LoadState from '../ui/LoadState.vue';
import PersonMark from '../ui/PersonMark.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';

const props = defineProps<{ org: string; organization: string; owner: boolean }>();

const profile = useProfileStore();
const dialog = useDialogStore();
const router = useRouter();
const members = useResource((signal) => profile.ask('GET /api/o/{org}/members', { org: props.org, signal }));

const isMe = (m: OrganizationMember) => m.id === profile.me?.id;

const changing = useAction(async (m: OrganizationMember, role: Role) => {
  await profile.ask('PATCH /api/o/{org}/members/{person}', { org: props.org, person: m.id, body: { role } });
  // Whoever gives their own role up sees another page.
  await Promise.all([members.reload(), isMe(m) ? profile.loaded.reload() : undefined]);
}, { failed: t('The role was not changed.'), key: (m) => m.id });

const removing = useAction(async (m: OrganizationMember) => {
  await profile.ask('DELETE /api/o/{org}/members/{person}', { org: props.org, person: m.id });
  if (!isMe(m)) return members.reload();
  // The first page leads to the organization that is open, which this was.
  await profile.loaded.reload();
  await router.push('/');
}, { failed: t('The member was not removed.'), key: (m) => m.id });

type Command = 'owner' | 'member' | 'remove';
function commands(m: OrganizationMember): MenuItem<Command>[] {
  const role: MenuItem<Command> = m.role === 'owner'
    ? { id: 'member', label: t('Make member') }
    : { id: 'owner', label: t('Make owner') };
  return [...(props.owner ? [role] : []), { id: 'remove', label: isMe(m) ? t('Leave…') : t('Remove…'), danger: true }];
}

async function run(m: OrganizationMember, command: Command) {
  if (command !== 'remove') return void changing.run(m, command);
  const sure = await dialog.confirm(isMe(m)
    ? { title: t('Leave {0}?', props.organization), message: t('Your computers are disconnected. To rejoin, you need a new invitation.'), confirmLabel: t('Leave'), danger: true }
    : { title: t('Remove {0}?', m.name), message: t('They lose access immediately, and their computers are disconnected.'), confirmLabel: t('Remove'), danger: true });
  if (sure) await removing.run(m);
}
</script>

<template>
  <SettingsCard title="Members">
    <LoadState v-slot="{ value }" :of="members" failed="The members could not be loaded.">
      <div v-for="m in value" :key="m.id" class="row">
        <PersonMark class="member" :name="m.name" :picture="m.picture" :size="20" />
        <div class="row-main in-line">
          <span class="row-title">{{ m.name }}<span v-if="isMe(m)" class="row-help"> · you</span></span>
          <span v-if="m.email" class="row-help">{{ m.email }}</span>
        </div>
        <div class="row-end">
          <span class="row-help">{{ labelOf(ROLE, m.role) }}</span>
          <AppMenu
            v-if="owner || isMe(m)" :items="commands(m)" :label="t('Actions for {0}', m.name)" button-class="icon-btn at-end"
            :disabled="changing.busy(m.id) || removing.busy(m.id)" @select="run(m, $event)"
          />
        </div>
      </div>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
/* As close to the name as every other mark. */
.member {
  margin-right: calc(var(--gap-inline) - var(--gap-row));
}
</style>
