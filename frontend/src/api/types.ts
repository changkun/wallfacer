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
  BoardRules, CalendarSettings, Day, OrganizationRules, OrganizationSpending, OrganizationsHere, OtherDevices, ReviewTranscript, RoutineRuns, Schedule, SharedRemark,
  SpeechSettings, Storage, StoredCopy, TeamBoardHere, TeamRules, Workspace, WorkspaceList, WorkspaceState,
} from './types.gen';
import type { BoardTask as TaskOfBoard, BoardTaskDetail as DetailOfBoard, EnvConfig, SharedBoardView as ViewOfBoard, SharedTask as TaskShown, TaskStatus, TeamBoardState, TeamWorkspace as WorkspaceShown } from './types.gen';

/** The server passes on no status that it does not know. */
export type SharedTask = TaskShown & { status: TaskStatus };
export type BoardTask = TaskOfBoard & { status: TaskStatus };
export type BoardTaskDetail = DetailOfBoard & { status: TaskStatus };
export type BoardText = BoardTaskDetail['wrote'];
export type SharedBoardView = Omit<ViewOfBoard, 'tasks'> & { tasks: BoardTask[] };
export type TeamWorkspace = Omit<WorkspaceShown, 'tasks'> & { tasks: SharedTask[] };
export interface TeamBoardNews { state: TeamBoardState; view: SharedBoardView }

// A field that is left out stays as it is.
export type EnvUpdatePayload = Partial<EnvConfig> & {
  /** The secrets to take away. An empty one means that it stays as it is. */
  remove?: ('oauth_token' | 'api_key' | 'openai_api_key' | 'cursor_api_key')[];
};
