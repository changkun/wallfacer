// What a place of the console is called wherever something leads to it or names it: the project that
// it is the page of, or else the page as nav.ts has it.
import type { RouteLocation } from 'vue-router';
import { projectOf } from '../lib/links';
import { useProjectsStore } from '../projects/projects';
import { pageOf } from './nav';

export function usePlaceName() {
  const projects = useProjectsStore();
  return (at: Pick<RouteLocation, 'path' | 'query'>): string | undefined => {
    const project = projectOf(at.path);
    return project === undefined ? pageOf(at)?.label : projects.find(project)?.name;
  };
}
