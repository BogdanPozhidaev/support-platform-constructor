BEGIN;
SET LOCAL search_path = support, pg_catalog;

CREATE ROLE support_api NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE support_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE support_scanner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;

GRANT USAGE ON SCHEMA support TO support_api,support_worker,support_scanner;
GRANT SELECT ON schema_version TO support_api,support_worker,support_scanner;
GRANT SELECT ON dispatch_projects TO support_worker,support_scanner;
GRANT SELECT ON analytics_coverage TO support_api;
GRANT SELECT, INSERT ON ticket_state_history TO support_api;
GRANT USAGE ON SEQUENCE ticket_state_history_ordinal_seq TO support_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON
 accounts,sessions,recovery,limits,auth_failures,projects,memberships,invites,transfers,configs,
 channels,customers,tickets,messages,deliveries,inbox,receipts,notifications,hooks,hook_jobs,
 settings,preferences,workflows,drafts,exports,role_permissions,automation_rules TO support_api;
GRANT SELECT, INSERT ON audit,security_events,attachments TO support_api;
GRANT UPDATE (state,digest,clean_digest,source_ref,cleanup_pending,message_id) ON attachments TO support_api;

-- PostgreSQL row locking requires UPDATE privilege on at least one column.
ALTER TABLE projects ADD COLUMN job_lock smallint NOT NULL DEFAULT 0 CHECK (job_lock=0);
GRANT SELECT (id,owner,archived), UPDATE (job_lock) ON projects TO support_worker;
GRANT SELECT (id,enabled) ON accounts TO support_worker;
GRANT SELECT (project_id,account,role,active) ON memberships TO support_worker;
GRANT SELECT (project_id,version,notify_due) ON configs TO support_worker;
GRANT SELECT (project_id,file_days,message_days) ON settings TO support_worker;
GRANT SELECT (project_id,role,allowed) ON role_permissions TO support_worker;
GRANT SELECT (project_id,id,customer,state,assignee,config_version,due_at,closed_at,seq) ON tickets TO support_worker;
GRANT SELECT (project_id,id,destination,secret,active) ON hooks TO support_worker;
GRANT SELECT (project_id,id,channel,address) ON customers TO support_worker;
GRANT SELECT, UPDATE (state,attempt,available,lease) ON deliveries TO support_worker;
GRANT SELECT, UPDATE (available,state,attempt) ON hook_jobs TO support_worker;
GRANT SELECT, UPDATE (snapshot_seq,status) ON exports TO support_worker;
GRANT SELECT (project_id,id,token,setup,active,next_setup), UPDATE (next_setup,active,setup) ON channels TO support_worker;
GRANT SELECT (project_id,id,ticket,seq,body), UPDATE (body) ON messages TO support_worker;
GRANT INSERT ON notifications,audit TO support_worker;

ALTER TABLE attachments
 ADD COLUMN scan_checked boolean NOT NULL DEFAULT false,
 ADD COLUMN scan_digest bytea CHECK (scan_digest IS NULL OR length(scan_digest)=32);
CREATE INDEX attachment_scan_results ON attachments(project_id,created_at,id)
 WHERE state='quarantine' AND scan_checked;
GRANT SELECT, UPDATE (state,digest,clean_digest,source_ref,cleanup_pending,fetch_attempt,fetch_after) ON attachments TO support_worker;
GRANT SELECT (project_id,id,state,digest,created_at,scan_checked), UPDATE (scan_checked,scan_digest) ON attachments TO support_scanner;

CREATE FUNCTION support.guard_attachment_promotion() RETURNS trigger LANGUAGE plpgsql
SET search_path = support, pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.state='ready' OR NEW.scan_checked OR NEW.scan_digest IS NOT NULL THEN
   RAISE EXCEPTION 'attachment promotion denied' USING ERRCODE='42501';
  END IF;
  RETURN NEW;
 END IF;
 IF NEW.state='ready' AND OLD.state<>'ready'
    AND (NOT pg_has_role(current_user,'support_worker','USAGE') OR OLD.state<>'quarantine'
    OR NOT OLD.scan_checked OR OLD.scan_digest IS NULL OR NEW.clean_digest IS DISTINCT FROM OLD.scan_digest) THEN
  RAISE EXCEPTION 'attachment promotion denied' USING ERRCODE='42501';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER attachment_promotion BEFORE INSERT OR UPDATE OF state ON attachments
 FOR EACH ROW EXECUTE FUNCTION support.guard_attachment_promotion();

REVOKE ALL ON ALL TABLES IN SCHEMA support FROM support_app,support_dispatch;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA support FROM support_app,support_dispatch;
REVOKE USAGE ON SCHEMA support FROM support_app,support_dispatch;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
INSERT INTO schema_version VALUES (12);
COMMIT;
