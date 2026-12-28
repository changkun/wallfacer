import { computed, type ComputedRef } from 'vue';

/**
 * A computed value that stays the same object while its content is the same, so that what shows it is not drawn
 * again. For plain data that depends on the clock or on all tasks, which change far more often than what is said
 * of them.
 */
export function steady<T>(of: () => T): ComputedRef<T> {
  return computed<T>((before) => {
    const now = of();
    return before !== undefined && JSON.stringify(before) === JSON.stringify(now) ? before : now;
  });
}
