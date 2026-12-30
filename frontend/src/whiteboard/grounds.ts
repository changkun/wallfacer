// The colors behind a drawing that Excalidraw offers. It turns them in the dark, with the drawing.
import { t } from '../i18n';

export const GROUNDS = [
  { color: '#ffffff', name: t('White') },
  { color: '#f8f9fa', name: t('Gray') },
  { color: '#f5faff', name: t('Blue') },
  { color: '#fffce8', name: t('Yellow') },
  { color: '#fdf8f6', name: t('Brown') },
] as const;
