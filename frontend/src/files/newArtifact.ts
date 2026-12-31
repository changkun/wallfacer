import { useChatWindowStore } from '../chat/chatWindow';
import { t } from '../i18n';

/** Opens a new chat with the beginning of a request in its field. An agent makes the artifact. */
export function useNewArtifact() {
  const chat = useChatWindowStore();
  return () => { chat.begin({ text: t('Make a web page that shows ') }); };
}
