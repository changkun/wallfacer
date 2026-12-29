// The types of what the server sends. Those that the server's Go types are
// written out to come from types.gen.ts, here under the names the console uses.
export type {
  Account, DeviceBy, DeviceCode, DeviceWay, OtherDevice, AgentDefinition as Agent, BoardAct, BoardPart, BoardPerson, BoardTask, BoardTaskDetail, SharedBoard, SharedBoardView, TeamBoardNews, TeamBoardState, AgentEvent, AgentToolCall, AgentUsage, ArtifactInfo, ArtifactList, AttachedFile, BackupSettings, Calendar, CalendarAccount, CalendarConnecting, CalendarEvent, ChatAcknowledgement, ChatCommand, ChatMessage, ChatStart, ChatMode, ChatOutcome, ChatPromptUndoResult,
  ChatSession, ChatSessionList, ChatUndoResult, Computer, ConnectionState, Daily, DefinitionProblem,
  DeviceSignInProgress as DevicePollResponse, DeviceSignInRequest, DeviceSignIn as DeviceStartResponse, DocEntry, EditableEvent, EnvConfig, EventFixed, EventPerson, EventPlan, ExecutionEnvironment, FailureCategory,
  FileEntry, FileSaved, FlowDefinition as Flow, FlowStep, FoldersChanged, GitHubApp, GitHubConnection, GoogleAppSettings, Graph, GraphEdge, GraphNode,
  Invitation, LinearConnection, Message, MessageTopic, Morning, Notice, OrganizationChoice, OrganizationHere, OrganizationMember, OrganizationPlace, OrganizationShipping, PlannedEvent, Profile, Project, Question, Remark, RetryRecord, ReviewOutcome, Role, RoutineRun, Sender, SessionChange, SlackConnection,
  SandboxActivity, AccountModels, AccountTestResponse, ServerSettings as ServerConfig, SignInAddress, SignInFailure, SignInIdentity, SignInService,
  SpanResult, SpecDispatchResult, SpecGroup, SpecHeader, SpecIndex, SpecNode, SpecProgress, SpecRefusal, SpecStaleCandidate, SpecStaleCandidates,
  SpecStaleDismissed, SpecStatus, SpecTransitionResult, SpecTree, SpecUndispatchResult, SystemPrompt as SystemPromptTemplate, Task, TaskCommit, TaskCounts,
  TaskDiff, TaskEvent, TaskEventsPage, TaskOversight, TaskPage, TaskPromptEntry, TaskRecord, TasksArchived, TaskStatus, TasksUnarchived, TaskUsage, TeamPerson, TeamWorkspaceGone,
  TurnUsageRecord, WaitingChatMessage, WaitingComputer,
  BoardRules, CalendarSettings, Day, OrganizationRules, OrganizationSpending, OrganizationsHere, OtherDevices, ReviewTranscript, RoutineRuns, Schedule, SharedRemark, SharedTask,
  SpeechSettings, Storage, StoredCopy, TeamBoardHere, TeamRules, TeamWorkspace, Workspace, WorkspaceList, WorkspaceState,
} from './types.gen';
import type { BoardTaskDetail, EnvConfig } from './types.gen';

export type BoardText = BoardTaskDetail['wrote'];

// A field that is left out stays as it is.
export type EnvUpdatePayload = Partial<EnvConfig> & {
  /** The secrets to take away. An empty one means that it stays as it is. */
  remove?: ('oauth_token' | 'api_key' | 'openai_api_key' | 'cursor_api_key')[];
};
