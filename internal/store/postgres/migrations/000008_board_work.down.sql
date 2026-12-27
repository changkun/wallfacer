DROP TABLE board_notes, board_files, board_projects;
ALTER TABLE board_tasks DROP COLUMN project, DROP COLUMN files;
ALTER TABLE boards DROP COLUMN notes_at;
