// The types of what the server sends. Those that the server's Go types are
// written out to come from types.gen.ts, here under the names the console uses.
export type {
  Account, DeviceBy, DeviceCode, DeviceWay, OtherDevice, AgentDefinition as Agent, BoardAct, BoardPart, BoardPerson, SharedBoard, TeamBoardState, AgentEvent, AgentToolCall, AgentUsage, ArtifactInfo, ArtifactList, AttachedFile, BackupSettings, Calendar, CalendarAccount, CalendarConnecting, CalendarEvent, ChatAcknowledgement, ChatCommand, ChatMessage, ChatStart, ChatMode, ChatOutcome, ChatPromptUndoResult,
  ChatSession, ChatSessionList, ChatUndoResult, Computer, ConnectionState, Daily, DefinitionProblem,
  DeviceSignInProgress as DevicePollResponse, DeviceSignInRequest, DeviceSignIn as DeviceStartResponse, DocEntry, EditableEvent, EnvConfig, EventFixed, EventPerson, EventPlan, ExecutionEnvironment, FailureCategory,
  FileEntry, FileSaved, FlowDefinition as Flow, FlowStep, FoldersChanged, GitHubApp, GitHubConnection, GoogleAppSettings, Graph, GraphEdge, GraphNode,
  Invitation, LinearConnection, Message, MessageTopic, Morning, Notice, OrganizationChoice, OrganizationHere, OrganizationMember, OrganizationPlace, OrganizationShipping, PlannedEvent, Profile, Project, Question, Remark, RetryRecord, ReviewOutcome, Role, RoutineRun, Sender, SessionChange, SlackConnection,
  SandboxActivity, AccountModels, AccountTestResponse, ServerSettings as ServerConfig, SignInAddress, SignInFailure, SignInIdentity, SignInService,
  SpanResult, SpecDispatchResult, SpecGroup, SpecHeader, SpecIndex, SpecNode, SpecProgress, SpecRefusal, SpecStaleCandidate, SpecStaleCandidates,
  SpecStaleDismissed, SpecStatus, SpecTransitionResult, SpecTree, SpecUndispatchResult, SystemPrompt as SystemPromptTemplate, Task, TaskCommit, TaskCounts,
  TaskDiff, TaskEvent, TaskEventsPage, TaskOversight, TaskPage, TaskPromptEntry, TaskRecord, TasksArchived, TaskStatus, TasksUnarchived, TaskUsage, TeamPerson, TeamWorkspaceGone,
  TurnUsageRecord, WaitingChatMessage, WaitingComputer,
} from './types.gen';
import type { BoardRules as RulesHere, OrganizationsHere as OrganizationsJoined, OtherDevices as DevicesFound, OrganizationRules as RulesOfOrganization, OrganizationSpending as SpentInOrganization, TeamRules as WrittenRules, BoardTask as BoardTaskRecord, BoardTaskDetail as BoardTaskWhole, CalendarSettings as ConnectedCalendars, Day as TheDay, EnvConfig, ReviewTranscript as Transcript, RoutineRuns as RunsOfRoutines, Schedule as ScheduleAnswer, SharedBoardView as BoardView, SharedRemark, SharedTask as SharedTaskRecord, SpeechSettings as ChosenSpeech, Storage as StorageOnDisk, StoredCopy, TaskStatus, TeamBoardHere as TeamBoardFound, TeamBoardState, TeamWorkspace as TeamWorkspaceRecord, WorkspaceRecord, WorkspaceList as ListOfWorkspaces, WorkspaceState as OpenWorkspace } from './types.gen';

// Full is a type whose lists, at any depth, are never null: the server writes an
// empty one.
type Listed<T> = Exclude<T, null> extends unknown[] ? Exclude<T, null> : T;
export type Full<T> = T extends (infer E)[] ? Full<E>[] : T extends object ? { [K in keyof T]: Full<Listed<T[K]>> } : T;

export type Workspace = Full<WorkspaceRecord>;
export type WorkspaceList = Omit<ListOfWorkspaces, 'workspaces'> & { workspaces: Workspace[] | null };
export type WorkspaceState = Omit<OpenWorkspace, 'workspace'> & { workspace: Workspace };
export type ReviewTranscript = Full<Transcript>;
export type Schedule = Full<ScheduleAnswer>;
export type RoutineRuns = Full<RunsOfRoutines>;
export type CalendarSettings = Full<ConnectedCalendars>;
export type Day = Full<TheDay>;
export type SpeechSettings = Full<ChosenSpeech>;
export type { SharedRemark };
export type TeamRules = Full<WrittenRules>;
export type BoardRules = Full<RulesHere>;
export type OrganizationsHere = Full<OrganizationsJoined>;
export type OtherDevices = Full<DevicesFound>;
export type OrganizationRules = Full<RulesOfOrganization>;
export type OrganizationSpending = Full<SpentInOrganization>;
/** The server passes on no status that it does not know. */
export type { StoredCopy };
export type Storage = Full<StorageOnDisk>;
export type SharedTask = Full<SharedTaskRecord> & { status: TaskStatus };
export type BoardTask = Full<BoardTaskRecord> & { status: TaskStatus };
export type BoardTaskDetail = Full<BoardTaskWhole> & { status: TaskStatus };
export type BoardText = BoardTaskDetail['wrote'];
export type SharedBoardView = Omit<Full<BoardView>, 'tasks'> & { tasks: BoardTask[] };
export interface TeamBoardNews { state: TeamBoardState; view: SharedBoardView }
export type TeamBoardHere = Full<TeamBoardFound>;
export type TeamWorkspace = Omit<TeamWorkspaceRecord, 'tasks'> & { tasks: SharedTask[] };

// A field that is left out stays as it is.
export type EnvUpdatePayload = Partial<EnvConfig> & {
  /** The secrets to take away. An empty one means that it stays as it is. */
  remove?: ('oauth_token' | 'api_key' | 'openai_api_key' | 'cursor_api_key')[];
};
