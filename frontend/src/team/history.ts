// What happened to a task on the board of a team, as the lines of its conversation.
import type { BoardTaskDetail, SharedBoardView } from '../api/types';
import { t } from '../i18n';
import type { Said } from '../task/remarks';
import { nameOf, personOf, titleOf } from './board';

type Entry = BoardTaskDetail['entries'][number];

/** What somebody did, behind their name. before is what had happened until then. */
function did({ what, other = '', person }: Entry, before: Entry[], view: SharedBoardView): string {
  switch (what) {
    case 'wrote': return t('created the task');
    case 'changed': return t('edited the task');
    case 'took': return other ? t('took over from {0}', nameOf(view, other)) : t('took the task');
    case 'asked': return t('asked {0} to take it', nameOf(view, other));
    case 'declined': return before.findLast((e) => e.what === 'asked')?.other === person ? t('declined') : t('withdrew the request');
    case 'gave_back': return t('gave the task back');
    case 'started': return t('started work');
    case 'finished': return t('finished the task');
    case 'called_off': return t('cancelled the task');
    default: return '';
  }
}

/** The messages and all else that happened, the first one first. */
export function historyOf({ entries }: Pick<BoardTaskDetail, 'entries'>, view: SharedBoardView, isNew: (e: Entry) => boolean): Said[] {
  return entries.map((e, i) => {
    const said = e.what === 'said';
    return {
      id: e.id, name: titleOf(view, e.person), portrait: personOf(view, e.person)?.name, picture: personOf(view, e.person)?.picture,
      text: said ? e.text ?? '' : did(e, entries.slice(0, i), view), sent: e.at, event: !said, fresh: said && isNew(e),
    };
  });
}
