-- The people of a server, their organizations and their computers, for
-- internal/server/directory. Whatever opens something is kept as a hash.
CREATE TABLE people (
  id      text PRIMARY KEY,
  name    text NOT NULL,
  email   text NOT NULL,
  picture text NOT NULL,
  org     text NOT NULL, -- the organization they had open last, or empty
  created timestamptz NOT NULL
);

CREATE TABLE identities (
  id      text PRIMARY KEY,
  person  text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  service text NOT NULL,
  issuer  text NOT NULL,
  subject text NOT NULL,
  name    text NOT NULL,
  email   text NOT NULL,
  added   timestamptz NOT NULL,
  UNIQUE (subject, issuer)
);
CREATE INDEX identities_person ON identities (person);

CREATE TABLE sessions (
  id     text PRIMARY KEY,
  person text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  ends   timestamptz NOT NULL
);
CREATE INDEX sessions_person ON sessions (person);
CREATE INDEX sessions_ends ON sessions (ends);

CREATE TABLE organizations (
  id      text PRIMARY KEY,
  slug    text NOT NULL UNIQUE,
  name    text NOT NULL,
  created timestamptz NOT NULL
);

CREATE TABLE memberships (
  id     text PRIMARY KEY,
  org    text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  person text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  role   text NOT NULL CHECK (role IN ('owner', 'member')),
  since  timestamptz NOT NULL,
  UNIQUE (person, org)
);
CREATE INDEX memberships_org ON memberships (org);

CREATE TABLE invitations (
  id        text PRIMARY KEY,
  secret    text NOT NULL UNIQUE,
  org       text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  by_person text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  created   timestamptz NOT NULL,
  ends      timestamptz NOT NULL
);
CREATE INDEX invitations_org ON invitations (org);

CREATE TABLE edges (
  id      text PRIMARY KEY,
  secret  text NOT NULL UNIQUE,
  person  text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  org     text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name    text NOT NULL,
  created timestamptz NOT NULL,
  seen    timestamptz NOT NULL
);
CREATE INDEX edges_person ON edges (person);

-- An edge that waits for somebody to confirm its code. Person and org are empty
-- until then, so they refer to nothing.
CREATE TABLE edge_joins (
  id     text PRIMARY KEY,
  code   text NOT NULL UNIQUE,
  name   text NOT NULL,
  person text NOT NULL,
  org    text NOT NULL,
  ends   timestamptz NOT NULL
);
