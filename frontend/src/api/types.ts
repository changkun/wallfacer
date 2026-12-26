// The types of what the server sends. Those that the server's Go types are
// written out to come from types.gen.ts, here under the names the console uses.
export type {
  Account, AgentDefinition as Agent, ArtifactInfo, ArtifactList, AttachedFile, BackupSettings, Calendar, CalendarAccount, CalendarConnecting, CalendarEvent, ChatAcknowledgement, ChatCommand, ChatMessage, ChatMode, ChatOutcome, ChatPromptUndoResult,
  ChatSession, ChatSessionList, ChatUndoResult, Computer, CoordinationOptIn, CoordinationState, CoordinationStatus, Daily, DefinitionProblem,
  DeviceSignInProgress as DevicePollResponse, DeviceSignIn as DeviceStartResponse, DocEntry, EditableEvent, EnvConfig, EventFixed, EventPerson, EventPlan, ExecutionEnvironment, FailureCategory,
  FileEntry, FileSaved, FlowDefinition as Flow, FlowStep, FoldersChanged, GitHubApp, GitHubConnection, GoogleAppSettings, Graph, GraphEdge, GraphNode, HarnessID,
  Invitation, Message, MessageTopic, Morning, Notice, OrganizationChoice, OrganizationMember, OrganizationPlace, OrganizationShipping, OrganizationSwitch, PlannedEvent, Profile, Question, Remark, RetryRecord, ReviewOutcome, Role, Sender,
  SandboxActivity, SandboxTestResponse, ServerSettings as ServerConfig, SignInAddress, SignInFailure, SignInIdentity, SignInPage, SignInService,
  SpanResult, SpecComment, SpecCommentList, SpecCommentPerson, SpecCommentThread,
  SpecDispatchResult, SpecGroup, SpecHeader, SpecIndex, SpecNode, SpecProgress, SpecRefusal, SpecStaleCandidate, SpecStaleCandidates,
  SpecStaleDismissed, SpecStatus, SpecTransitionResult, SpecTree, SpecUndispatchResult, SystemPrompt as SystemPromptTemplate, Task, TaskCommit, TaskCounts,
  TaskDiff, TaskEvent, TaskOversight, TaskPage, TaskPromptEntry, TaskRecord, TasksArchived, TaskStatus, TasksUnarchived, TaskUsage, TeamPerson, TeamWorkspaceGone,
  TurnUsageRecord, WaitingChatMessage, WaitingComputer,
} from './types.gen';
import type { CalendarSettings as ConnectedCalendars, Day as TheDay, EnvConfig, HarnessID, ReviewTranscript as Transcript, Schedule as ScheduleAnswer, SharedRemark, SharedTask as SharedTaskRecord, SpeechSettings as ChosenSpeech, TaskStatus, TaskTrace as Trace, TeamWorkspace as TeamWorkspaceRecord, WorkspaceRecord, WorkspaceState as OpenWorkspace } from './types.gen';

// Full is a type whose lists, at any depth, are never null: the server writes an
// empty one.
type Listed<T> = Exclude<T, null> extends unknown[] ? Exclude<T, null> : T;
export type Full<T> = T extends (infer E)[] ? Full<E>[] : T extends object ? { [K in keyof T]: Full<Listed<T[K]>> } : T;

export type Workspace = Full<WorkspaceRecord>;
export type WorkspaceState = Omit<OpenWorkspace, 'workspace'> & { workspace: Workspace };
export type TaskTrace = Full<Trace>;
export type ReviewTranscript = Full<Transcript>;
export type Schedule = Full<ScheduleAnswer>;
export type CalendarSettings = Full<ConnectedCalendars>;
export type Day = Full<TheDay>;
export type SpeechSettings = Full<ChosenSpeech>;
export type { SharedRemark };
/** The server passes on no status that it does not know. */
export type SharedTask = Full<SharedTaskRecord> & { status: TaskStatus };
export type TeamWorkspace = Omit<TeamWorkspaceRecord, 'tasks'> & { tasks: SharedTask[] };

// A field that is left out stays as it is; an empty harness is no choice.
export type EnvUpdatePayload = Partial<Omit<EnvConfig, 'default_sandbox'>> & { default_sandbox?: HarnessID | '' };
