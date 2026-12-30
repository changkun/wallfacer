// What is open on the page and goes with a message to the chat.
import { beforeEach, expect, it } from 'vitest';
import { h, nextTick, ref } from 'vue';
import { aChat, attach, serveChats, specTree } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { aSpec } from '../../tests/specs';
import { control, field, fill, press, settle, show, stores, textIn, wordsOf } from '../../tests/page';
import Topbar from '../shell/Topbar.vue';
import { useConfigStore } from '../stores/config';
import { useSpecStore } from '../stores/specs';
import ChatWindow from './ChatWindow.vue';
import { useChatWindowStore } from './chatWindow';
import { useSubject } from './subject';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});
const attached = () => { const el = document.querySelector('[aria-label="Attached"]'); return el ? wordsOf(el) : ''; };
const message = () => textIn(field('Message'));

/** A page with a note open, beside the chat, which knows none yet. */
async function open(note = ref('Meeting'), at = '/notes/n1') {
  const chat = serveChats([aChat('a', 'Rail')], { 'GET /specs/tree': specTree(aSpec('specs/login.md', { title: 'Login' })) });
  const Page = {
    setup() {
      useSubject(() => {
        const name = note.value;
        return name ? { kind: 'note', id: name, name, give: async () => ({ text: `About ${name}.` }) } : null;
      });
      return () => null;
    },
  };
  await show({ render: () => [h(Topbar), h(Page), useChatWindowStore().open ? h(ChatWindow) : null] }, { pinia, at });
  await settle();
  return { chat, note };
}

it('goes with the message when the chat is opened over it, by the one button that opens it', async () => {
  const { chat } = await open();
  expect(document.querySelectorAll('[aria-label="Chat"]')).toHaveLength(1);
  await press('Chat');
  expect(attached()).toBe('Note: Meeting');
  await fill(field('Message'), '/explain it');
  await press('Send');
  expect(chat.posted()).toMatchObject([{ message: '/explain it\n\nAbout Meeting.' }]);
  expect(attached()).toBe('');
});

it('can go without a word of the person', async () => {
  const { chat } = await open();
  await press('Chat');
  await press('Send');
  expect(chat.posted()).toMatchObject([{ message: 'About Meeting.' }]);
});

it('is taken off with one press, and attached by hand from then on', async () => {
  const { chat } = await open();
  await press('Chat');
  await press('Remove Meeting');
  await fill(field('Message'), 'Hello');
  await press('Send');
  expect(chat.posted()).toMatchObject([{ message: 'Hello' }]);
  await attach('This note');
  expect(attached()).toBe('Note: Meeting');
  await press('Insert');
  expect(() => control('This note')).toThrow();
});

it('is only offered in a window that is open already', async () => {
  const { note } = await open(ref(''));
  await press('Chat');
  await press('Insert');
  expect(() => control('This note')).toThrow();
  note.value = 'Meeting';
  await nextTick();
  expect(attached()).toBe('');
  expect(control('This note')).toBeTruthy();
});

it('stays with a message that was begun when the page shows something else, and not with an empty one', async () => {
  const { note } = await open();
  await press('Chat');
  note.value = 'Review';
  await settle();
  expect([attached(), message()]).toEqual(['', '']);
  await attach('This note');
  await fill(field('Message'), 'Sum it up');
  note.value = 'Planning';
  await settle();
  expect([attached(), message()]).toEqual(['', 'Sum it up\n\nAbout Review.']);
});

it('is the spec on Plan, which one press takes off as well', async () => {
  const { chat } = await open(ref(''), '/plan');
  await useSpecStore().fetchTree();
  useSpecStore().focusSpec('specs/login.md');
  await press('Chat');
  expect(attached()).toBe('Spec: Login');
  await press('Remove Login');
  await fill(field('Message'), 'Hello');
  await press('Send');
  expect(chat.posted()[0].message).toBe('Hello');
  expect(chat.posted()[0].focused_spec).toBeUndefined();
});
