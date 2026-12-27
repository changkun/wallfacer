-- What the agents of a member have used in a month for work under the rules of an
-- organization, as each of their computers says it. There is one row for each of its
-- ledgers and months, and none where the organization has it that nobody is told.
CREATE TABLE member_spending (
  id       text PRIMARY KEY, -- of the four that follow
  org      text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  person   text NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  ledger   text NOT NULL,
  month    text NOT NULL, -- as in 2026-12
  usd      double precision NOT NULL,
  tokens   bigint NOT NULL,
  unpriced bigint NOT NULL -- those of the tokens whose agents say no cost
);
CREATE INDEX member_spending_org ON member_spending (org);
