// What waits for the person, as the server answers it.
import type { Inbox, InboxItem } from '../src/api/types.gen';
import { minutesAgo } from './shipping';

export function anItem(id: string, over: Partial<InboxItem> = {}): InboxItem {
  return { id, kind: 'task', workspace: 'one', project: { id: '', name: 'General' }, title: id, why: '', at: minutesAgo(5), path: `/board?task=${id}`, repository: null, ...over };
}

export const inboxOf = (...items: InboxItem[]): Inbox => ({ items, unread: [] });
