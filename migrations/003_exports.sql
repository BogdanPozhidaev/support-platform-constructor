BEGIN;
CREATE TABLE support.exports(
 project_id uuid NOT NULL, id uuid NOT NULL DEFAULT gen_random_uuid(), ticket uuid NOT NULL,
 actor uuid NOT NULL REFERENCES support.accounts, status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','ready','expired','failed')),
 expires timestamptz NOT NULL DEFAULT now()+interval '10 minutes', created_at timestamptz NOT NULL DEFAULT now(), snapshot_seq bigint,
 PRIMARY KEY(project_id,id),FOREIGN KEY(project_id,ticket) REFERENCES support.tickets
);
ALTER TABLE support.exports ENABLE ROW LEVEL SECURITY;
ALTER TABLE support.exports FORCE ROW LEVEL SECURITY;
CREATE POLICY scoped ON support.exports USING (project_id=support.tenant()) WITH CHECK(project_id=support.tenant());
GRANT SELECT,INSERT,UPDATE,DELETE ON support.exports TO support_app;
CREATE INDEX export_queue ON support.exports(project_id,created_at) WHERE status='queued';
CREATE INDEX session_owner ON support.sessions(account);
CREATE INDEX session_family ON support.sessions(family);
CREATE INDEX audit_time ON support.audit(project_id,at DESC);
CREATE INDEX hook_ready ON support.hook_jobs(project_id,available) WHERE state='queued';
INSERT INTO support.schema_version VALUES(3);
COMMIT;
