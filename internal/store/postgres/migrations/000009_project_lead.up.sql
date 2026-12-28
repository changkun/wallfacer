-- Who leads a project of a shared board. Without one, that is the owner of the board.
ALTER TABLE board_projects ADD COLUMN lead text NOT NULL DEFAULT '';
