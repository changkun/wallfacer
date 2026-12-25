// The types of what the server sends. Those that the server's Go types are
// written out to come from types.gen.ts, here under the names the console uses.
export type {
  AgentDefinition as Agent, ArtifactInfo, ArtifactList, ChatAcknowledgement, ChatCommand, ChatMessage, ChatMode, ChatOutcome, ChatPromptUndoResult,
  ChatSession, ChatSessionList, ChatUndoResult, CoordinationOptIn, CoordinationState, CoordinationStatus, DefinitionProblem,
  DeviceSignInProgress as DevicePollResponse, DeviceSignIn as DeviceStartResponse, DocEntry, EnvConfig, ExecutionEnvironment, FailureCategory,
  FileEntry, FileSaved, FlowDefinition as Flow, FlowStep, FoldersChanged, Graph, GraphEdge, GraphNode, HarnessID, RetryRecord, ReviewOutcome,
  SandboxActivity, SandboxTestResponse, ServerSettings as ServerConfig, SignInPage, SpanResult, SpecComment, SpecCommentList, SpecCommentThread,
  SpecDispatchResult, SpecGroup, SpecHeader, SpecIndex, SpecNode, SpecProgress, SpecRefusal, SpecStaleCandidate, SpecStaleCandidates,
  SpecStaleDismissed, SpecStatus, SpecTransitionResult, SpecTree, SpecUndispatchResult, SystemPrompt as SystemPromptTemplate, Task, TaskCommit,
  TaskDiff, TaskEvent, TaskOversight, TaskPage, TaskPromptEntry, TaskPulls, TaskRecord, TasksArchived, TaskStatus, TasksUnarchived, TaskUsage,
  TurnUsageRecord, KeyedWorkspace as WorkspaceGroup,
} from './types.gen';
import type { EnvConfig, HarnessID, ReviewTranscript as Transcript, TaskTrace as Trace, WorkspaceRecord } from './types.gen';

// Full is a type whose lists are never null: the server writes an empty one.
type Full<T> = { [K in keyof T]: Exclude<T[K], null> extends (infer E)[] ? Full<E>[] : Exclude<T[K], null> };

export type Workspace = Full<WorkspaceRecord>;
export type TaskTrace = Full<Trace>;
export type ReviewTranscript = Full<Transcript>;

// A field that is left out stays as it is; an empty harness is no choice.
export type EnvUpdatePayload = Partial<Omit<EnvConfig, 'default_sandbox'>> & { default_sandbox?: HarnessID | '' };

// Written by the sign-in library, which has no type to write out.
export interface Me {
  sub: string;
  email: string;
  name: string;
  picture?: string;
  auth_url?: string;
}
