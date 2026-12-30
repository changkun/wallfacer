// What the editor itself says: its search, its fields and the folding of lines.
import { EditorState } from '@codemirror/state';
import { t } from '../i18n';

export const editorWords = EditorState.phrases.of({
  Find: t('Find'),
  Replace: t('Replace'),
  next: t('next'),
  previous: t('previous'),
  all: t('all'),
  'match case': t('match case'),
  regexp: t('regexp'),
  'by word': t('by word'),
  replace: t('replace'),
  'replace all': t('replace all'),
  close: t('close'),
  'current match': t('current match'),
  'on line': t('on line'),
  'replaced $ matches': t('replaced $ matches'),
  'replaced match on line $': t('replaced match on line $'),
  'Go to line': t('Go to line'),
  go: t('go'),
  'Fold line': t('Fold line'),
  'Unfold line': t('Unfold line'),
  'Folded lines': t('Folded lines'),
  'Unfolded lines': t('Unfolded lines'),
  to: t('to'),
  'folded code': t('folded code'),
  unfold: t('unfold'),
  Completions: t('Completions'),
  'Selection deleted': t('Selection deleted'),
});
