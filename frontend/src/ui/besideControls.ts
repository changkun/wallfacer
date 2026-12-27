/** For a press anywhere on a row that opens something, where it is not meant for a control in it. */
export const besideControls = (open: () => void) => (press: MouseEvent) => {
  const meant = (press.target as Element).closest('a, button, input, label, [role="menu"]');
  if (!meant && !getSelection()?.toString()) open();
};
