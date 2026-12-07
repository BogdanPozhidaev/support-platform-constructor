BEGIN;
ALTER TABLE support.sessions ADD COLUMN registration_hash text;
INSERT INTO support.schema_version VALUES(7);
COMMIT;
