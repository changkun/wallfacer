-- How an organization ships, as an owner proposes it to the others. There is no row
-- while nobody has said it.

CREATE TABLE organization_shipping (
  id            text PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
  land          text NOT NULL,
  check_command text NOT NULL,
  release       text NOT NULL,
  command       text NOT NULL
);
