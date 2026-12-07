BEGIN;
SET LOCAL search_path = support, pg_catalog;

ALTER TABLE tickets
 ADD COLUMN subject text NOT NULL DEFAULT '' CHECK (length(subject) <= 160),
 ADD COLUMN priority text NOT NULL DEFAULT 'normal' CHECK (priority IN ('low','normal','high','urgent')),
 ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN last_message_at timestamptz,
 ADD COLUMN last_customer_message_at timestamptz,
 ADD COLUMN last_operator_message_at timestamptz;

DO $$
DECLARE project uuid;
BEGIN
 FOR project IN SELECT project_id FROM dispatch_projects LOOP
  PERFORM set_config('app.project',project::text,true);
  WITH activity AS (
   SELECT ticket, max(created_at) AS latest,
    max(created_at) FILTER (WHERE kind='incoming') AS customer,
    max(created_at) FILTER (WHERE kind='reply') AS operator
   FROM messages WHERE project_id=project GROUP BY ticket
  ), changes AS (
   SELECT object_ref, max(at) AS latest FROM audit WHERE project_id=project
   AND action IN ('ticket.claimed','ticket.assign','ticket.transition') GROUP BY object_ref
  )
  UPDATE tickets t SET updated_at=greatest(t.created_at,t.closed_at,a.latest,c.latest),
   last_message_at=a.latest,last_customer_message_at=a.customer,last_operator_message_at=a.operator
  FROM tickets old LEFT JOIN activity a ON a.ticket=old.id LEFT JOIN changes c ON c.object_ref=old.id
  WHERE old.project_id=project AND (t.project_id,t.id)=(old.project_id,old.id);
 END LOOP;
 PERFORM set_config('app.project','',true);
END $$;

CREATE FUNCTION support.touch_ticket() RETURNS trigger LANGUAGE plpgsql
SET search_path = support, pg_catalog AS $$
BEGIN
 NEW.updated_at := greatest(OLD.updated_at,clock_timestamp());
 RETURN NEW;
END $$;
CREATE TRIGGER ticket_update_time BEFORE UPDATE ON tickets FOR EACH ROW
WHEN ((OLD.state,OLD.assignee,OLD.subject,OLD.priority,OLD.seq) IS DISTINCT FROM
      (NEW.state,NEW.assignee,NEW.subject,NEW.priority,NEW.seq))
EXECUTE FUNCTION support.touch_ticket();

CREATE INDEX tickets_assignee_idx ON tickets(project_id,assignee,id);
CREATE INDEX tickets_priority_idx ON tickets(project_id,priority,id);
INSERT INTO schema_version VALUES (9);
COMMIT;
