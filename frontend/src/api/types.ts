// The types of what the server sends. Those that the server's Go types are
// written out to come from types.gen.ts, here under the names the console uses.
export type {
  Account, AccountTestResponse, AgentDefinition as Agent, AgentEvent, AgentToolCall, AgentUsage,
  AttachedFile, BackupSettings, BoardAct, BoardPart, BoardPerson, BoardRules, BoardTask, BoardTaskDetail, Calendar,
  CalendarAccount, CalendarConnecting, CalendarEvent, CalendarSettings, ChangeSize, ChatAcknowledgement, ChatChange, ChatChangeKind, ChatCommand, ChatMessage, ChatNews, ChatNewsState,
  ChatSession, ChatStart, Computer, ConnectionState, Daily, DefinitionProblem, DeviceBy, DeviceCode,
  DeviceSignIn as DeviceStartResponse, DeviceSignInProgress as DevicePollResponse, DeviceWay, DocEntry, EditableEvent,
  EnvConfig, EventPlan, FileEntry, FileSaved, FlowDefinition as Flow, FlowStep,
  FoldersChanged, GitHubApp, GitHubConnection, GoogleAppSettings, Graph, GraphEdge, GraphNode, Invitation,
  LinearConnection, Message, MessageTopic, Morning, NewSpec, Notice, OrganizationHere, OrganizationMember, OrganizationRules,
  OrganizationAtLatere, OrganizationsHere, OrganizationShipping, OrganizationSpending, OtherDevice, OtherDevices, PageFile, PlannedEvent, Profile,
  ProjectHere as Project, Question, Remark, Requirement, Role, RoutineRun, Schedule, Sender, ServerSettings as ServerConfig,
  SharedBoardView, SharedRemark, SharedTask, SignInIdentity, SignInService,
  SlackConnection, SpanResult, SpecGroup, SpecHeader, SpecIndex, SpecNode, SpecProgress, SpecRefusal,
  SpecStaleCandidate, SpecStatus, SpecTree, SpeechSettings, Storage, Task, TaskCounts, TaskEvent,
  TaskEventsPage, TaskPage, TaskPromptEntry, TaskRecord, TaskStatus, TaskUsage, TeamBoardHere, TeamBoardNews,
  TeamBoardState, TeamPerson, TeamRules, TeamWorkspace, TeamWorkspaceGone, TouchedFile, TurnUsageRecord, WaitingChatMessage,
  Workspace, WorkspaceList, WorkspaceState,
} from './types.gen';
import type { BoardTaskDetail } from './types.gen';

export type BoardText = BoardTaskDetail['wrote'];
