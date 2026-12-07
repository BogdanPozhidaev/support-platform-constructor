BEGIN;
SET LOCAL search_path = support, pg_catalog;

CREATE TABLE analytics_coverage (started_at timestamptz NOT NULL);
INSERT INTO analytics_coverage VALUES (clock_timestamp());
GRANT SELECT ON analytics_coverage TO support_app;

CREATE TABLE ticket_state_history (
 project_id uuid NOT NULL,
 ticket uuid NOT NULL,
 ordinal bigint GENERATED ALWAYS AS IDENTITY,
 at timestamptz NOT NULL,
 state text NOT NULL,
 assignee uuid,
 PRIMARY KEY(project_id,ticket,ordinal),
 FOREIGN KEY(project_id,ticket) REFERENCES tickets(project_id,id)
);
ALTER TABLE ticket_state_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket_state_history FORCE ROW LEVEL SECURITY;
CREATE POLICY scoped ON ticket_state_history USING (project_id=support.tenant()) WITH CHECK (project_id=support.tenant());
GRANT SELECT, INSERT ON ticket_state_history TO support_app;
GRANT USAGE ON SEQUENCE ticket_state_history_ordinal_seq TO support_app;
CREATE INDEX ticket_history_cutoff_idx ON ticket_state_history(project_id,ticket,at DESC,ordinal DESC);
CREATE INDEX tickets_created_idx ON tickets(project_id,created_at);
CREATE INDEX tickets_closed_idx ON tickets(project_id,closed_at) WHERE closed_at IS NOT NULL;

DO $$
DECLARE project uuid;
BEGIN
 FOR project IN SELECT project_id FROM dispatch_projects LOOP
  PERFORM set_config('app.project',project::text,true);
  INSERT INTO ticket_state_history(project_id,ticket,at,state,assignee)
   SELECT project_id,id,(SELECT started_at FROM analytics_coverage),state,assignee FROM tickets WHERE project_id=project;
 END LOOP;
 PERFORM set_config('app.project','',true);
END $$;

CREATE FUNCTION support.record_ticket_state() RETURNS trigger LANGUAGE plpgsql
SET search_path = support, pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' OR (OLD.state,OLD.assignee) IS DISTINCT FROM (NEW.state,NEW.assignee) THEN
  INSERT INTO ticket_state_history(project_id,ticket,at,state,assignee)
   VALUES(NEW.project_id,NEW.id,clock_timestamp(),NEW.state,NEW.assignee);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER record_ticket_state AFTER INSERT OR UPDATE OF state,assignee ON tickets
 FOR EACH ROW EXECUTE FUNCTION support.record_ticket_state();

INSERT INTO schema_version VALUES (11);
COMMIT;
