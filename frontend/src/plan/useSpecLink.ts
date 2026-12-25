import { specLink } from '../lib/links';
import { useSpecStore } from '../stores/specs';

/** The address of a spec. It names the folder only where there are several. */
export function useSpecLink() {
  const specs = useSpecStore();
  return (path: string, folder = '') => specLink(path, specs.folders.length > 1 ? folder : '');
}
