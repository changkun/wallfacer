// The links by which a text names a task or a spec: [Export the week](task:1a2b3c4d) and
// [Export](spec:specs/export.md). The words are for whoever reads the text itself; the console
// shows what the link names, see ui/named.ts. Agents are told of these links in
// internal/agentsession/chat.md, and the server reads them in internal/mention.

export interface Named {
  kind: 'task' | 'spec';
  /** The ID of a task, or the first 8 characters of it, and the path of a spec. */
  of: string;
}

const TASK = /^task:([\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}|[\da-f]{8})$/;
/** A path below the folder of the repository: no step of it leads up, and none is empty. */
const SPEC = /^spec:((?!\.{1,2}\/)[^\s/\\:?#<>"][^/\\:?#<>"\n]*(?:\/(?!\.{1,2}\/)[^/\\:?#<>"\n]+)*\.md)$/;

/** What an address names, or null for any that is not exactly one of the two. */
export function namedBy(address: string): Named | null {
  const [, task] = TASK.exec(address) ?? [];
  if (task) return { kind: 'task', of: task };
  const [, spec] = SPEC.exec(address) ?? [];
  return spec ? { kind: 'spec', of: spec } : null;
}

/** Whether an address begins as one of them does. It leads nowhere else, whatever follows. */
export const wouldName = (address: string) => /^(?:task|spec):/i.test(address);

/** A task or a spec with its name, as it is written into a text. */
export function linkTo(words: string, { kind, of }: Named): string {
  const name = words.replace(/\s+/g, ' ').trim().replace(/[\\[\]`<]/g, '\\$&');
  const address = `${kind}:${of}`;
  return `[${name}](${/[\s()]/.test(address) ? `<${address}>` : address})`;
}
