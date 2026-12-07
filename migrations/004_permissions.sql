BEGIN;
CREATE TABLE support.role_permissions(project_id uuid NOT NULL REFERENCES support.projects,role text NOT NULL CHECK(role IN ('operator','moderator')),allowed text[] NOT NULL,version bigint NOT NULL,PRIMARY KEY(project_id,role));
ALTER TABLE support.role_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE support.role_permissions FORCE ROW LEVEL SECURITY;
CREATE POLICY scoped ON support.role_permissions USING(project_id=support.tenant()) WITH CHECK(project_id=support.tenant());
GRANT SELECT,INSERT,UPDATE,DELETE ON support.role_permissions TO support_app;
INSERT INTO support.schema_version VALUES(4);
COMMIT;
