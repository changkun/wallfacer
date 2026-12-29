import { beforeEach, describe, expect, it } from 'vitest';
import type { SpecNode } from '../api/types';
import { aChat, message, serveChats } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { field, fill, key, openWorkspace, settle, show, stores } from '../../tests/page';
import { aSpec, aTree } from '../../tests/specs';
import { useConfigStore } from '../stores/config';
import { useSpecStore } from '../stores/specs';
import ChatWindow from './ChatWindow.vue';
import { useChatWindowStore } from './chatWindow';

const OLD = 'specs/web/menu.md';
const NEW = 'specs/web/login.md';
const made = { path: NEW, folder: '/w/app' };

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});

/** Plan with a spec open and the window of the chat over it. */
async function plan(chats = [aChat('a')], messages: Parameters<typeof message>[] = []) {
  const specs: SpecNode[] = [aSpec(OLD, { title: 'The menu' })];
  const server = serveChats(chats, { 'GET /specs/tree': () => aTree({ '/w/app': specs }) });
  server.state.messages.a = messages.map((m) => message(...m));
  server.state.makes['/create Login'] = made;
  useSpecStore().focusSpec(OLD);
  useChatWindowStore().show();
  await show(ChatWindow, { pinia, at: '/plan' });
  return { server, there: () => specs.push(aSpec(NEW, { title: 'Login' })) };
}
async function send(text: string) {
  await fill(field('Message'), text);
  await key(field('Message'), 'Enter');
}
const opened = () => useSpecStore().focusedSpecPath;
const links = () => [...document.querySelectorAll('[role="log"] a')].map((a) => a.textContent);

describe('a spec that a message makes', () => {
  it('is opened in place of the one that was open, also by the first message of a chat', async () => {
    for (const chats of [[aChat('a')], []]) {
      const { there } = await plan(chats);
      there();
      await send('/create Login');
      expect(opened()).toBe(NEW);
      expect(links()).toEqual(['Login']);
      document.body.innerHTML = '';
      pinia = stores();
      useConfigStore().server = settingsWith();
    }
  });

  it('is opened when the agent makes it with its answer', async () => {
    openWorkspace('one', ['/w/app', '/w/lib']);
    const { server, there } = await plan();
    await send('Write it down');
    expect(opened()).toBe(OLD);
    there();
    await server.finish('Here it is.', { new_specs: [made] });
    expect(opened()).toBe(NEW);
    expect(links()).toEqual(['The menu', 'Login']);
    expect(document.querySelector('[role="log"]')!.textContent).toContain('New spec: Login in app');
  });

  it('stays closed when it was made before the page was loaded, or in a chat out of sight', async () => {
    const { server, there } = await plan(undefined, [['user', '/create Login', { new_specs: [made] }], ['assistant', 'Done.']]);
    there();
    await settle();
    expect(opened()).toBe(OLD);
    await send('And now?');
    useChatWindowStore().show(false);
    await settle();
    await server.finish('This.', { new_specs: [made] });
    expect(opened()).toBe(OLD);
  });
});
