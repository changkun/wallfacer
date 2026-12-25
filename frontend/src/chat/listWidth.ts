// How wide the list of the chats is. Pulled below LIST_FOLDS it goes away.
export const LIST_WIDTH = { min: 200, max: 480, first: 248 };
export const LIST_FOLDS = 150;

export const fitList = (width: number) => Math.min(LIST_WIDTH.max, Math.max(LIST_WIDTH.min, Math.round(width)));

/** The width as it was stored. */
export function listWidth(stored: string | null): number {
  const width = parseInt(stored ?? '', 10);
  return Number.isNaN(width) ? LIST_WIDTH.first : fitList(width);
}
