BEGIN;
ALTER TABLE support.memberships ADD COLUMN invite_id uuid;
ALTER TABLE support.memberships ADD FOREIGN KEY(project_id,invite_id) REFERENCES support.invites(project_id,id);
INSERT INTO support.schema_version VALUES(2);
COMMIT;
