export function mountCopy(): void {
  for (const button of document.querySelectorAll<HTMLButtonElement>('[data-copy]')) {
    const name = button.textContent!;
    let back: Timer | undefined;
    button.addEventListener('click', async () => {
      const done = await copy(button.dataset.copy!, button.previousElementSibling!);
      button.textContent = done ? button.dataset.done! : button.dataset.failed!;
      clearTimeout(back);
      back = setTimeout(() => { button.textContent = name; }, 2500);
    });
  }
}

/** Copies text, or selects it where the browser refuses the clipboard. */
async function copy(text: string, shown: Element): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    getSelection()?.selectAllChildren(shown);
    return false;
  }
}
