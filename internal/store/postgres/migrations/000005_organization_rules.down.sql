DROP INDEX edges_org;
ALTER TABLE edges DROP COLUMN rules_number, DROP COLUMN version;
DROP TABLE organization_rules;
