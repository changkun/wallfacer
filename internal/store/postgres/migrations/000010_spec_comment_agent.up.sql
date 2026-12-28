-- An agent of the author wrote the comment. Those that are there already have lost the mark,
-- and nothing says which of them it was.
ALTER TABLE spec_comments ADD COLUMN agent boolean NOT NULL DEFAULT false;
