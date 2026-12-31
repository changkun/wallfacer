// Gives a comment to its agent right after it was saved. When that fails the comment is there and
// says that it is not sent, so the failure is told in a toast and the text is not written again.
import { t } from '../i18n';
import { useAction } from '../ui/action';
import { useThreadStore } from './threads';

export function useGiving() {
  const threads = useThreadStore();
  const giving = useAction((about: string, thread: string) => threads.give(about, thread), { failed: t('The comment was not sent.'), key: (_, thread) => thread });
  return (about: string, thread: string) => { void giving.run(about, thread); };
}
