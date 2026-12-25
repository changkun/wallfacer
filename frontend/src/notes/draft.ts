// Hands a proposal to the chat, as a message that is not sent: its words come from
// what others said, so the person reads them first.
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW } from '../chat/talks';
import { titleOf } from './facts';
import type { Note, Proposal } from './server';

export function useDraft() {
  const chats = useChatStore();
  const chatWindow = useChatWindowStore();

  function begin(text: string) {
    const typed = chats.kept(NEW).text.trimEnd(); // It may be there from before, and is not lost.
    chats.keep(NEW, { text: typed ? `${typed}\n\n${text}` : text });
    chats.choose(NEW);
    chatWindow.show();
  }
  return {
    discuss: (note: Note, p: Proposal) => begin(`About “${p.title}” from the note “${titleOf(note)}” (${note.id}):\n\n${p.prompt}`),
    // The note is not named: a spec is a file of a repository, which others may read.
    askForSpec: (p: Proposal) => begin(`Write a spec with the title “${p.title}”.\n\n${p.prompt}`),
  };
}
