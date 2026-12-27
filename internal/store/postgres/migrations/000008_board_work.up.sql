-- What belongs to the tasks of a shared board: the projects that it is divided into, the files
-- that go with a text, and the notes that somebody has shared.
ALTER TABLE boards ADD COLUMN notes_at bigint NOT NULL DEFAULT 0; -- the revision at which a note changed last
ALTER TABLE board_tasks
  ADD COLUMN project text NOT NULL DEFAULT '', -- empty for the first one
  ADD COLUMN files   text NOT NULL DEFAULT ''; -- JSON, or empty

CREATE TABLE board_projects (
  id      text PRIMARY KEY, -- the board and the project
  board   text NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
  project text NOT NULL,
  name    text NOT NULL,
  goal    text NOT NULL,
  specs   text NOT NULL, -- JSON
  created timestamptz NOT NULL,
  closed  timestamptz NOT NULL, -- the year 1 while it is open
  version bigint NOT NULL
);
CREATE INDEX board_projects_board ON board_projects (board);

CREATE TABLE board_files (
  id      text PRIMARY KEY, -- the board and the file
  board   text NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
  file    text NOT NULL,
  name    text NOT NULL,
  size    bigint NOT NULL,
  type    text NOT NULL,
  since   timestamptz NOT NULL,
  content bytea NOT NULL
);
CREATE INDEX board_files_board ON board_files (board);
-- Most are pictures and archives, which do not become smaller.
ALTER TABLE board_files ALTER COLUMN content SET STORAGE EXTERNAL;

CREATE TABLE board_notes (
  id         text PRIMARY KEY, -- the board and the note
  board      text NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
  note       text NOT NULL,
  title      text NOT NULL,
  text       text NOT NULL,
  at         timestamptz NOT NULL,
  people     text[] NOT NULL,
  project    text NOT NULL,
  shared_by  text NOT NULL,
  changed_by text NOT NULL,
  version    bigint NOT NULL
);
CREATE INDEX board_notes_board ON board_notes (board);
