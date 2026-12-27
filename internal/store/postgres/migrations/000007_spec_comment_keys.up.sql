-- Whoever has shown the key with this hash gets the thread, see internal/coordinator/access.go.
-- It is empty for a thread whose author has shown none.
ALTER TABLE spec_comment_threads ADD COLUMN key_hash text NOT NULL DEFAULT '';
