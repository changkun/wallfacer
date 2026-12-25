// The types of what the server sends. Those that the server's Go types are
// written out to come from types.gen.ts, here under the names the console uses.
export type {
  Account, AgentDefinition as Agent, ArtifactInfo, ArtifactList, ChatAcknowledgement, ChatCommand, ChatMessage, ChatMode, ChatOutcome, ChatPromptUndoResult,
  ChatSession, ChatSessionList, ChatUndoResult, CoordinationOptIn, CoordinationState, CoordinationStatus, DefinitionProblem,
  DeviceSignInProgress as DevicePollResponse, DeviceSignIn as DeviceStartResponse, DocEntry, EnvConfig, ExecutionEnvironment, FailureCategory,
  FileEntry, FileSaved, FlowDefinition as Flow, FlowStep, FoldersChanged, GitHubApp, GitHubConnection, Graph, GraphEdge, GraphNode, HarnessID, Message, OrganizationSwitch, RetryRecord, ReviewOutcome,
  SandboxActivity, SandboxTestResponse, ServerSettings as ServerConfig, SignInPage, SpanResult, SpecComment, SpecCommentList, SpecCommentThread,
  SpecDispatchResult, SpecGroup, SpecHeader, SpecIndex, SpecNode, SpecProgress, SpecRefusal, SpecStaleCandidate, SpecStaleCandidates,
  SpecStaleDismissed, SpecStatus, SpecTransitionResult, SpecTree, SpecUndispatchResult, SystemPrompt as SystemPromptTemplate, Task, TaskCommit, TaskCounts,
  TaskDiff, TaskEvent, TaskOversight, TaskPage, TaskPromptEntry, TaskPulls, TaskRecord, TasksArchived, TaskStatus, TasksUnarchived, TaskUsage,
  TurnUsageRecord, WaitingChatMessage,
} from './types.gen';
import type { EnvConfig, HarnessID, ReviewTranscript as Transcript, TaskTrace as Trace, WorkspaceRecord, WorkspaceState as OpenWorkspace } from './types.gen';

// Full is a type whose lists, at any depth, are never null: the server writes an
// empty one.
type Listed<T> = Exclude<T, null> extends unknown[] ? Exclude<T, null> : T;
export type Full<T> = T extends (infer E)[] ? Full<E>[] : T extends object ? { [K in keyof T]: Full<Listed<T[K]>> } : T;

export type Workspace = Full<WorkspaceRecord>;
export type WorkspaceState = Omit<OpenWorkspace, 'workspace'> & { workspace: Workspace };
export type TaskTrace = Full<Trace>;
export type ReviewTranscript = Full<Transcript>;

// A field that is left out stays as it is; an empty harness is no choice.
export type EnvUpdatePayload = Partial<Omit<EnvConfig, 'default_sandbox'>> & { default_sandbox?: HarnessID | '' };
