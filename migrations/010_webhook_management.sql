BEGIN;
SET LOCAL search_path = support, pg_catalog;
ALTER TABLE hooks ADD COLUMN version bigint NOT NULL DEFAULT 1,
 ADD COLUMN revoked_at timestamptz;

DO $$
DECLARE project uuid;
BEGIN
 FOR project IN SELECT project_id FROM dispatch_projects LOOP
  PERFORM set_config('app.project',project::text,true);
  UPDATE hooks SET revoked_at=now() WHERE project_id=project AND NOT active;
  UPDATE hook_jobs j SET state='cancelled' WHERE j.project_id=project AND j.state='queued'
   AND EXISTS(SELECT 1 FROM hooks h WHERE (h.project_id,h.id)=(j.project_id,j.hook) AND NOT h.active);
 END LOOP;
 PERFORM set_config('app.project','',true);
END $$;

CREATE INDEX hook_delivery_queue_idx ON hook_jobs(project_id,available) WHERE state='queued';
CREATE INDEX hook_delivery_status_idx ON hook_jobs(project_id,hook,available DESC,event_id);
INSERT INTO schema_version VALUES (10);
COMMIT;
