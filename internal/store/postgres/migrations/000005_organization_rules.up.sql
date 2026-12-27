-- What an organization requires of work in its repositories. There is no row while no
-- owner has said anything.
CREATE TABLE organization_rules (
  id     text PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
  number bigint NOT NULL, -- grows with each change
  rules  text NOT NULL    -- JSON
);

-- What a computer has said when it asked for the rules last. The version of Wallfacer is
-- empty for one that has never asked.
ALTER TABLE edges
  ADD COLUMN rules_number bigint NOT NULL DEFAULT 0,
  ADD COLUMN version      text   NOT NULL DEFAULT '';
CREATE INDEX edges_org ON edges (org);
