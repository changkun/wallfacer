// The streams of events. What changes the state tells them, and each page that follows hears it.

/** An event as the server writes it. */
export const eventText = (name: string, data: unknown) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`;

export class Channels {
  private readonly listeners = new Map<string, Set<(text: string) => void>>();

  /** Follows the stream at an address until the function it returns is called. */
  listen(stream: string, hear: (text: string) => void): () => void {
    const all = this.listeners.get(stream) ?? new Set();
    this.listeners.set(stream, all.add(hear));
    return () => { all.delete(hear); };
  }

  tell(stream: string, name: string, data: unknown) {
    for (const hear of this.listeners.get(stream) ?? []) hear(eventText(name, data));
  }
}
