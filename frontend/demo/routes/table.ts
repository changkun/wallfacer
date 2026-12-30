// How the demo answers a route: with a function for each, whose types come from the contract of
// the API. A route that changes in the server therefore breaks the build of the demo.
import type { AnswerOf, BodyOf, Route } from '../../src/stores/call';
import type { Board } from '../work';
import type { World } from '../world';
import type { Talk } from '../talk';

export interface Demo { world: World; board: Board; talk: Talk }

export interface Given<R extends Route> {
  /** What stands for the braces of the route. */
  at: Record<string, string>;
  query: URLSearchParams;
  body: BodyOf<R>;
}

type Answered<R extends Route> = (demo: Demo, given: Given<R>) => AnswerOf<R> | Promise<AnswerOf<R>>;
export type Table = { [R in Route]?: Answered<R> };

/** A route of a table for which the type of its body no longer matters. */
export interface Found { answer: (demo: Demo, given: Given<Route>) => unknown; at: Record<string, string> }

export function finder(...tables: Table[]) {
  // "/tasks/sizes" is no task of that name, so an address without a gap is looked at first.
  const gaps = ([route]: [string, unknown]) => route.split('{').length;
  const all = tables.flatMap((table) => Object.entries(table)).sort((a, b) => gaps(a) - gaps(b)).map(([route, answer]) => {
    const [method, address] = route.split(' ');
    return { method, pattern: new RegExp(`^${address.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{(\w+)\}/g, '(?<$1>[^/]+)') || '/'}$`), answer: answer as Found['answer'] };
  });
  return (method: string, path: string): Found | undefined => {
    for (const { method: its, pattern, answer } of all) {
      const match = its === method ? pattern.exec(path) : null;
      if (match) return { answer, at: { ...match.groups } };
    }
    return undefined;
  };
}
