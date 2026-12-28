// Hands a proposal to the chat, as a message that is not sent: its words come from
// what others said, so the person reads them first.
import { useChatWindowStore } from '../chat/chatWindow';
import type { Note, Proposal } from './server';

export function useDraft() {
  const { begin } = useChatWindowStore();
  return {
    discuss: (note: Note, p: Proposal) => begin({ text: `About “${p.title}” from the note “${note.name}” (${note.id}):\n\n${p.prompt}` }),
    // The note is not named: a spec is a file of a repository, which others may read.
    askForSpec: (p: Proposal) => begin({ text: `Write a spec with the title “${p.title}”.\n\n${p.prompt}` }),
  };
}
