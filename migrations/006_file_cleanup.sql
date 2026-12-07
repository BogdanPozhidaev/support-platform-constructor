BEGIN;
ALTER TABLE support.attachments ADD COLUMN cleanup_pending boolean NOT NULL DEFAULT false;
UPDATE support.attachments SET cleanup_pending=true WHERE state IN ('ready','rejected','deleted');
CREATE INDEX attachment_cleanup ON support.attachments(project_id,id) WHERE cleanup_pending;
INSERT INTO support.schema_version VALUES(6);
COMMIT;
