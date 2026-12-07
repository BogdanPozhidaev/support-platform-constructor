BEGIN;
SET LOCAL search_path = support, pg_catalog;
CREATE TABLE paused_inbox (
 project_id uuid NOT NULL,
 ticket uuid NOT NULL,
 ordinal bigint GENERATED ALWAYS AS IDENTITY,
 body text NOT NULL CHECK (length(body) BETWEEN 1 AND 16000),
 photo bytea,
 arrived_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,ticket,ordinal),
 FOREIGN KEY(project_id,ticket) REFERENCES tickets(project_id,id)
);
ALTER TABLE paused_inbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE paused_inbox FORCE ROW LEVEL SECURITY;
CREATE POLICY scoped ON paused_inbox USING (project_id=support.tenant()) WITH CHECK (project_id=support.tenant());
GRANT SELECT,INSERT,DELETE ON paused_inbox TO support_api;
GRANT USAGE ON SEQUENCE paused_inbox_ordinal_seq TO support_api;
INSERT INTO schema_version VALUES (13);
COMMIT;
