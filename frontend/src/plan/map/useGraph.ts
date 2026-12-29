// The specs and tasks of the workspace and what depends on what. The server works it out;
// what the streams tell of either is a reason to ask again.
import { computed, ref, type Ref } from 'vue';
import type { Graph as Answer, GraphNode } from '../../api/types';
import { call } from '../../stores/call';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useSpecStore } from '../../stores/specs';
import { useTaskStore } from '../../stores/tasks';
import { needsPerson } from '../../task/now';
import { useResource } from '../../ui/resource';
import { urgency } from '../next';
import { useNextOf } from '../steps';
import { graphOf, type Known } from './graph';

/** With wanted, the server is asked only while that is true. */
export function useGraph(archived: Ref<boolean> = ref(false), wanted: Ref<boolean> = ref(true)) {
  const workspace = useOpenWorkspaceStore();
  const specs = useSpecStore();
  const tasks = useTaskStore();
  const nextOf = useNextOf();
  const answer = useResource<Answer | undefined>((signal, have) => (wanted.value ? call('GET /graph', { query: { archived: archived.value ? 1 : undefined }, signal }) : Promise.resolve(have)), {
    reloadOn: [
      archived, wanted, () => specs.tree.map((s) => [s.path, s.spec.title, s.spec.status, s.spec.dispatched_task_id, s.spec.depends_on].join()).join(),
      () => tasks.tasks.map((t) => [t.id, t.status, t.title, t.depends_on].join()).join(),
    ],
    forgetOn: [() => workspace.foldersKey],
  });

  function know(node: GraphNode): Known {
    if (node.kind === 'spec') {
      const spec = specs.find(node.ref, node.workspace);
      return { status: spec?.state, waits: !!spec && urgency(spec, nextOf(spec)) !== undefined };
    }
    const task = tasks.find(node.ref);
    return { status: task?.kind === 'routine' ? 'routine' : undefined, waits: !!task && needsPerson(task) };
  }
  const graph = computed(() => graphOf(answer.data.value ?? { nodes: [], edges: [], critical_path: [], blocked: [] }, know));
  return { answer, graph };
}
