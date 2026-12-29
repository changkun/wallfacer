// The states that a person has hidden in the map, kept in the browser. What is finished is of no
// use for what comes next, so it is hidden at first.
import { getStored, setStored } from '../../lib/storage';

const KEY = 'wallfacer-mission-hidden-states';

// What is archived is in the map or not, whatever its state is.
export const hiddenStates = () => new Set((getStored(KEY) ?? 'done,cancelled').split(',').filter((state) => state && state !== 'archived'));
export const keepHidden = (states: ReadonlySet<string>) => { setStored(KEY, [...states].join()); };
