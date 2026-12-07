\set ON_ERROR_STOP on
SELECT current_database() ~ '^recovery_[a-z0-9_]+$' AS isolated_name \gset
\if :isolated_name
\else
\echo Refusing to modify any database outside the recovery_* namespace.
\quit 3
\endif
\if :{?recovery_isolated}
\else
\echo Confirm isolation with -v recovery_isolated=on after disconnecting ingress and workers.
\quit 3
\endif
\if :recovery_isolated
\else
\quit 3
\endif

BEGIN;
SET LOCAL search_path = support, pg_catalog;
UPDATE accounts SET enabled=false WHERE enabled;
DELETE FROM sessions;
DELETE FROM recovery;
DO $$
DECLARE project uuid;
BEGIN
 FOR project IN SELECT project_id FROM dispatch_projects LOOP
  PERFORM set_config('app.project',project::text,true);
  UPDATE invites SET state='revoked' WHERE project_id=project AND state IN ('issued','used');
  UPDATE transfers SET state='cancelled' WHERE project_id=project AND state='pending';
  UPDATE channels SET active=false,setup=NULL WHERE project_id=project AND (active OR setup IS NOT NULL);
  UPDATE hooks SET active=false,revoked_at=coalesce(revoked_at,now()),version=version+1
   WHERE project_id=project AND revoked_at IS NULL;
  UPDATE hook_jobs SET state='cancelled' WHERE project_id=project AND state='queued';
  UPDATE deliveries SET state='unknown',lease=NULL WHERE project_id=project AND state IN ('queued','retry','sending');
  UPDATE exports SET status='failed',snapshot_seq=NULL WHERE project_id=project AND status IN ('queued','ready');
  INSERT INTO audit(project_id,action) VALUES(project,'recovery.fenced');
 END LOOP;
 PERFORM set_config('app.project','',true);
END $$;
COMMIT;
