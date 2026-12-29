// Brings together two versions of a drawing that both come from an older one.
// Excalidraw's reconcileElements decides about a shape that both have, by its
// version. It cannot tell a new shape from one that the other side has deleted,
// because a saved drawing does not name what was deleted; that is found here.

/** What is needed of a shape to compare it. Excalidraw counts its version up with every change. */
export interface Shape {
  id: string;
  version: number;
  versionNonce: number;
  isDeleted?: boolean;
}

/** The version of each shape at the time when both sides were the same. */
export type Versions = Record<string, string>;

const versionOf = (shape: Shape) => `${shape.version}:${shape.versionNonce}`;

export function versionsOf(shapes: readonly Shape[]): Versions {
  return Object.fromEntries(shapes.filter((s) => !s.isDeleted).map((s) => [s.id, versionOf(s)]));
}

/** Whether a drawing has other shapes than those, or others of them. */
export function hasOther(shapes: readonly Shape[], known: Versions): boolean {
  const now = versionsOf(shapes);
  return Object.keys(now).length !== Object.keys(known).length || Object.entries(now).some(([id, v]) => known[id] !== v);
}

/**
 * Leaves out of each side what the other one has deleted, and of mine what only the others can
 * have changed. An agent that writes a drawing may count the version of a shape anew, and
 * Excalidraw would keep the older one. A shape that was changed on one side and deleted on the
 * other stays.
 */
export function ofBoth<L extends Shape, R extends Shape>(common: Versions, mine: readonly L[], theirs: readonly R[]): { mine: L[]; theirs: R[] } {
  const isMine = new Set(mine.map((s) => s.id));
  const untouched = (s: Shape) => common[s.id] === versionOf(s);
  return {
    mine: mine.filter((s) => !untouched(s)),
    theirs: theirs.filter((s) => isMine.has(s.id) || !untouched(s)),
  };
}
