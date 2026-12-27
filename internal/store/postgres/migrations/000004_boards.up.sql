-- The boards that a team shares, for internal/server/boards. They have what people write
-- about work, and nothing of the work itself: no output, no change, no folder.
CREATE TABLE boards (
  id       text PRIMARY KEY,
  org      text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name     text NOT NULL,
  owner    text NOT NULL,      -- a person, who may have left the organization
  revision bigint NOT NULL,    -- grows with each change of the board or of a task
  renewed  timestamptz NOT NULL, -- when its keys were made
  created  timestamptz NOT NULL
);
CREATE INDEX boards_org ON boards (org);

CREATE TABLE board_repositories (
  id         text PRIMARY KEY,
  board      text NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
  repository text NOT NULL,
  key        text NOT NULL -- a hash
);
CREATE INDEX board_repositories_board ON board_repositories (board);

-- The computers that have shown all keys of a board.
CREATE TABLE board_readers (
  id       text PRIMARY KEY,
  board    text NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
  computer text NOT NULL REFERENCES edges(id) ON DELETE CASCADE,
  person   text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  shown    timestamptz NOT NULL
);
CREATE INDEX board_readers_board ON board_readers (board);
CREATE INDEX board_readers_computer ON board_readers (computer);
CREATE INDEX board_readers_person ON board_readers (person);

-- Reporter, owner, asked and computer refer to nothing: who has left stays named, and
-- empty stands for nobody.
CREATE TABLE board_tasks (
  id           text PRIMARY KEY,
  board        text NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
  title        text NOT NULL,
  text         text NOT NULL,
  criteria     text NOT NULL,
  tags         text[] NOT NULL,
  needs        text[] NOT NULL,
  reporter     text NOT NULL,
  owner        text NOT NULL,
  computer     text NOT NULL,
  asked        text NOT NULL,
  asked_by     text NOT NULL,
  status       text NOT NULL,
  since        timestamptz NOT NULL,
  needs_person boolean NOT NULL,
  pulls        text[] NOT NULL,
  work         text NOT NULL, -- JSON, or empty
  position     bigint NOT NULL,
  version      bigint NOT NULL,
  changed_by   text NOT NULL,
  messages     bigint NOT NULL,
  last_by      text NOT NULL,
  last_at      timestamptz NOT NULL,
  gone         boolean NOT NULL,
  leaves       timestamptz NOT NULL, -- when the board does not show it any more
  revision     bigint NOT NULL,
  created      timestamptz NOT NULL
);
CREATE INDEX board_tasks_news ON board_tasks (board, revision);

CREATE TABLE board_entries (
  id     text PRIMARY KEY,
  board  text NOT NULL,
  task   text NOT NULL REFERENCES board_tasks(id) ON DELETE CASCADE,
  person text NOT NULL,
  what   text NOT NULL,
  other  text NOT NULL,
  text   text NOT NULL,
  at     timestamptz NOT NULL
);
CREATE INDEX board_entries_task ON board_entries (task);
CREATE INDEX board_entries_board ON board_entries (board);
