BEGIN;
CREATE TABLE support.automation_rules (
 project_id uuid NOT NULL REFERENCES support.projects,
 id uuid NOT NULL DEFAULT gen_random_uuid(),
 trigger_action text NOT NULL CHECK(trigger_action IN ('ticket.created','ticket.claimed','ticket.transition')),
 transition_state text CHECK(transition_state IN ('created','assigned','working','paused','closed')),
 enabled boolean NOT NULL,
 version bigint NOT NULL CHECK(version>0),
 PRIMARY KEY(project_id,id),
 CHECK(transition_state IS NULL OR trigger_action='ticket.transition')
);
ALTER TABLE support.automation_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE support.automation_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY scoped ON support.automation_rules USING (project_id=support.tenant()) WITH CHECK (project_id=support.tenant());
GRANT SELECT,INSERT,UPDATE,DELETE ON support.automation_rules TO support_app;
GRANT SELECT ON support.schema_version TO support_app;
INSERT INTO support.schema_version VALUES(8);
COMMIT;
