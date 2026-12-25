// The times of the demo. What happened today is so many minutes ago, and what
// happened earlier has a day and an hour on the clock of this computer, so that
// a day of the analytics gets the same work whenever the demo is started.
const NOW = Date.now();

export const minutesAgo = (minutes) => new Date(NOW - minutes * 60_000);

/** `day(3, '10:20')` is twenty past ten, three days ago. */
export function day(ago, clock) {
  const [hours, minutes] = clock.split(':').map(Number);
  const at = new Date(NOW);
  at.setDate(at.getDate() - ago);
  at.setHours(hours, minutes, 0, 0);
  return at;
}

export const later = (at, seconds) => new Date(at.getTime() + seconds * 1000);

/** The date alone, as the specs have it. */
export const dateOf = (at) => `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, '0')}-${String(at.getDate()).padStart(2, '0')}`;
